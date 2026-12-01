package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kondratjev/zepp-mcp-go/internal/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestWithUser(t *testing.T) {
	tests := []struct {
		name string
		user string
		want string
	}{
		{name: "unset", user: "", want: ""},
		{name: "named", user: "alice", want: "alice"},
		{name: "spaces preserved in context", user: "  alice  ", want: "  alice  "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := WithUser(context.Background(), tt.user)
			if got := UserID(ctx); got != tt.want {
				t.Fatalf("UserID() = %q, want %q", got, tt.want)
			}
			if got := profileName(ctx); got != strings.TrimSpace(tt.user) && tt.user != "" {
				t.Fatalf("profileName() = %q, want %q", got, strings.TrimSpace(tt.user))
			}
		})
	}
}

func TestNew(t *testing.T) {
	t.Setenv("ZEPP_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("ZEPP_APPTOKEN", "token-1")
	t.Setenv("ZEPP_REGION", "eu")
	t.Setenv("ZEPP_USER_ID", "777")
	s, err := New(mcp.NewServer(&mcp.Implementation{Name: "test", Version: "test"}, nil))
	if err != nil {
		t.Fatal(err)
	}
	if s.MCP() == nil || s.ConfigPath() == "" {
		t.Fatalf("server = %+v", s)
	}
	if got := s.Region(); got != "eu" {
		t.Fatalf("Region() = %q, want eu", got)
	}
	if status := s.AuthStatus(context.Background()); !status.Configured || status.UserID != "777" {
		t.Fatalf("status = %+v", status)
	}
}

func TestNewRejectsUnreadableConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ZEPP_CONFIG", dir)
	if _, err := New(mcp.NewServer(&mcp.Implementation{Name: "test", Version: "test"}, nil)); err == nil {
		t.Fatal("expected config error")
	}
}

func TestRegion(t *testing.T) {
	tests := []struct {
		name   string
		region string
		want   string
	}{
		{name: "default", region: "global", want: "global"},
		{name: "eu", region: "eu", want: "eu"},
		{name: "us", region: "us", want: "us"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewWithConfig(nil, &config.Config{Region: tt.region})
			if got := s.Region(); got != tt.want {
				t.Fatalf("Region() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestErrorResult(t *testing.T) {
	tests := []struct {
		name    string
		code    string
		message string
		hint    string
	}{
		{name: "with hint", code: "sync_failed", message: "upstream down", hint: "check credentials"},
		{name: "without hint", code: "invalid_metric", message: "unknown metric x", hint: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, _, err := ErrorResult(tt.code, tt.message, tt.hint)
			if err != nil {
				t.Fatal(err)
			}
			if res == nil || !res.IsError {
				t.Fatalf("result = %+v", res)
			}
			payload := decodeContent(t, res)
			errObj, _ := payload["error"].(map[string]any)
			if errObj["code"] != tt.code || errObj["message"] != tt.message {
				t.Fatalf("error = %v", errObj)
			}
			_, hasHint := errObj["hint"]
			if hasHint != (tt.hint != "") {
				t.Fatalf("hint = %v, want present=%v", errObj["hint"], tt.hint != "")
			}
		})
	}
}

func TestRedact(t *testing.T) {
	input := map[string]any{
		"apptoken": "secret",
		"nested":   []any{map[string]any{"Authorization": "secret", "value": 1}},
		"name":     "visible",
	}
	out, _ := Redact(input).(map[string]any)
	encoded, _ := json.Marshal(out)
	if strings.Contains(string(encoded), "secret") {
		t.Fatalf("secret leaked: %s", encoded)
	}
	if out["name"] != "visible" {
		t.Fatalf("redacted = %v", out)
	}
}

func TestClientWrappers(t *testing.T) {
	ts := time.Now().UnixMilli()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/users/me/events":
			writeAPITestJSON(w, map[string]any{"items": []any{map[string]any{"timestamp": ts, "value": map[string]any{
				"exerciseScore": 80, "totalScore": 120, "atl": 50, "ctl": 60, "tsb": -10,
				"exercisePlan": map[string]any{"heartRateLower": 120, "heartRateUpper": 150, "duration": 45, "intensity": "moderate"},
			}}}})
		case "/v2/watch/users/777/WatchSportStatistics/SPORT_LOAD":
			writeAPITestJSON(w, map[string]any{"items": []any{map[string]any{"dayId": "2026-11-30", "currnetDayTrainLoad": 85, "wtlSum": 420, "wtlSumOverreaching": 1}}})
		case "/v2/watch/users/777/WatchSportStatistics/VO2_MAX":
			writeAPITestJSON(w, map[string]any{"items": []any{map[string]any{"dayId": "2026-11-30", "vo2Max": 48}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	s := apiTestServer(t, upstream.URL)
	ctx := context.Background()
	load, err := s.TrainingLoad(ctx, "2026-11-30", "2026-11-30")
	if err != nil || len(load) != 1 || load[0].ATL != 50 || load[0].PlanMinutes != 45 {
		t.Fatalf("TrainingLoad() = %+v, err = %v", load, err)
	}
	sport, err := s.SportLoad(ctx, "2026-11-30", "2026-11-30")
	if err != nil || len(sport) != 1 || sport[0].WeeklyLoad != 420 || !sport[0].Overreaching {
		t.Fatalf("SportLoad() = %+v, err = %v", sport, err)
	}
	vo2, err := s.VO2Max(ctx, "2026-11-30", "2026-11-30")
	if err != nil || len(vo2) != 1 || vo2[0]["vo2Max"].(float64) != 48 {
		t.Fatalf("VO2Max() = %+v, err = %v", vo2, err)
	}
}

func TestClientWrappersPropagateUpstreamErrors(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	defer upstream.Close()
	s := apiTestServer(t, upstream.URL)
	_, err := s.TrainingLoad(context.Background(), "2026-11-30", "2026-11-30")
	if err == nil || !strings.Contains(err.Error(), "apptoken rejected") {
		t.Fatalf("TrainingLoad() error = %v", err)
	}
}

func TestClientWrappersUnknownProfile(t *testing.T) {
	t.Setenv("ZEPP_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("ZEPP_APPTOKEN", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := NewWithConfig(mcp.NewServer(&mcp.Implementation{Name: "test", Version: "test"}, nil), cfg)
	ctx := context.Background()
	calls := map[string]func() error{
		"TrainingLoad": func() error {
			_, err := s.TrainingLoad(ctx, "2026-11-30", "2026-11-30")
			return err
		},
		"SportLoad": func() error {
			_, err := s.SportLoad(ctx, "2026-11-30", "2026-11-30")
			return err
		},
		"VO2Max": func() error {
			_, err := s.VO2Max(ctx, "2026-11-30", "2026-11-30")
			return err
		},
		"Snapshot": func() error {
			_, err := s.Snapshot(ctx, false)
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			err := call()
			if err == nil || !strings.Contains(err.Error(), "unknown profile") {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestSnapshotHonorsCanceledContext(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "slow", http.StatusInternalServerError)
	}))
	defer upstream.Close()
	s := apiTestServer(t, upstream.URL)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Snapshot(ctx, false); err == nil {
		t.Fatal("expected context error")
	}
}

func apiTestServer(t *testing.T, upstream string) *Server {
	t.Helper()
	t.Setenv("ZEPP_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("ZEPP_APPTOKEN", "token-1")
	t.Setenv("ZEPP_USER_ID", "777")
	t.Setenv("ZEPP_REGION", "global")
	t.Setenv("ZEPP_TIMEZONE", "UTC")
	t.Setenv("ZEPP_API_BASE", upstream)
	t.Setenv("ZEPP_WEIGHT_API", upstream)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	return NewWithConfig(mcp.NewServer(&mcp.Implementation{Name: "test", Version: "test"}, nil), cfg)
}

func decodeContent(t *testing.T, res *mcp.CallToolResult) map[string]any {
	t.Helper()
	for _, c := range res.Content {
		if text, ok := c.(*mcp.TextContent); ok {
			var out map[string]any
			if err := json.Unmarshal([]byte(text.Text), &out); err != nil {
				t.Fatalf("content = %q: %v", text.Text, err)
			}
			return out
		}
	}
	t.Fatal("no text content")
	return nil
}

func writeAPITestJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func TestSnapshotPersistsAndSyncsIncrementally(t *testing.T) {
	today := time.Now().Format("2006-01-02")
	var mu sync.Mutex
	var bandFrom []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/data/band_data.json":
			if r.URL.Query().Get("query_type") == "summary" {
				mu.Lock()
				bandFrom = append(bandFrom, r.URL.Query().Get("from_date"))
				mu.Unlock()
			}
			summary, _ := json.Marshal(map[string]any{"stp": map[string]any{"ttl": 1000, "dis": 800, "cal": 50}})
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{
				"uid": "777", "date_time": today, "summary": base64.StdEncoding.EncodeToString(summary),
			}}})
		case "/v1/sport/run/history.json":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"summary": []any{}}})
		case "/users/777/members/-1/weightRecords":
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	t.Setenv("ZEPP_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("ZEPP_API_BASE", srv.URL)
	t.Setenv("ZEPP_WEIGHT_API", srv.URL)
	t.Setenv("ZEPP_TIMEZONE", "UTC")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := NewWithConfig(mcp.NewServer(&mcp.Implementation{Name: "test", Version: "test"}, nil), cfg)
	ctx := context.Background()
	if _, err := s.Setup(ctx, SetupInput{AppToken: "token-1", Region: "global", Timezone: "UTC"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if s.loadSnapshot("default") == nil {
		t.Fatal("snapshot not persisted")
	}
	if _, err := s.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(bandFrom) < 5 {
		t.Fatalf("summary calls = %v", bandFrom)
	}
	last := len(bandFrom) - 1
	if bandFrom[last] <= bandFrom[last-2] {
		t.Fatalf("second sync did not use an incremental window: %v", bandFrom)
	}
	if bandFrom[last] < time.Now().AddDate(0, 0, -3).Format("2006-01-02") {
		t.Fatalf("second sync started too early: %v", bandFrom[last])
	}
}

func TestSetupAndProfileIsolation(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/data/band_data.json":
			if r.URL.Query().Get("query_type") == "summary" {
				writeAPITestJSON(w, map[string]any{"data": []any{map[string]any{"uid": "777", "date_time": "2026-11-30", "summary": map[string]any{"stp": map[string]any{"ttl": 100}}}}})
				return
			}
			writeAPITestJSON(w, map[string]any{"data": []any{}})
		case "/v1/sport/run/history.json":
			writeAPITestJSON(w, map[string]any{"data": map[string]any{"summary": []any{}}})
		case "/users/777/members/-1/weightRecords":
			writeAPITestJSON(w, map[string]any{"items": []any{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	t.Setenv("ZEPP_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("ZEPP_APPTOKEN", "")
	t.Setenv("ZEPP_API_BASE", upstream.URL)
	t.Setenv("ZEPP_WEIGHT_API", upstream.URL)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := NewWithConfig(mcp.NewServer(&mcp.Implementation{Name: "test", Version: "test"}, nil), cfg)

	profile, err := s.Setup(context.Background(), SetupInput{AppToken: "token-1", Region: "global", Timezone: "UTC", Profile: "work"})
	if err != nil {
		t.Fatal(err)
	}
	if profile.UserID != "777" || profile.Region != "global" {
		t.Fatalf("profile = %+v", profile)
	}
	if _, err := s.Snapshot(WithUser(context.Background(), "default"), false); err == nil || !strings.Contains(err.Error(), "unknown profile") {
		t.Fatalf("default profile snapshot error = %v", err)
	}
	snap, err := s.Snapshot(WithUser(context.Background(), "work"), false)
	if err != nil || snap.UserID != "777" || len(snap.Dailies) != 1 {
		t.Fatalf("work snapshot = %+v, err = %v", snap, err)
	}
}

func TestSetupValidation(t *testing.T) {
	t.Setenv("ZEPP_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := NewWithConfig(mcp.NewServer(&mcp.Implementation{Name: "test", Version: "test"}, nil), cfg)
	tests := []struct {
		name string
		in   SetupInput
		want string
	}{
		{name: "token required", in: SetupInput{AppToken: "  "}, want: "apptoken is required"},
		{name: "region validated", in: SetupInput{AppToken: "token-1", Region: "mars"}, want: "unsupported region"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.Setup(context.Background(), tt.in)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Setup() error = %v", err)
			}
		})
	}
}
