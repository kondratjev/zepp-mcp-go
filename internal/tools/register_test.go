package tools

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kondratjev/zepp-mcp-go/internal/api"
	"github.com/kondratjev/zepp-mcp-go/internal/config"
	"github.com/kondratjev/zepp-mcp-go/internal/zepp"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestParseDate(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
		ok    bool
	}{
		{name: "date", input: "2026-11-30", want: "2026-11-30", ok: true},
		{name: "date with spaces", input: " 2026-11-30 ", want: "2026-11-30", ok: true},
		{name: "rfc3339", input: "2026-11-30T10:11:12Z", want: "2026-11-30", ok: true},
		{name: "rfc3339 with offset", input: "2026-11-30T23:30:00+02:00", want: "2026-11-30", ok: true},
		{name: "rfc3339 nano", input: "2026-11-30T10:11:12.123456789Z", want: "2026-11-30", ok: true},
		{name: "date time", input: "2026-11-30 10:11:12", want: "2026-11-30", ok: true},
		{name: "empty", input: "", ok: false},
		{name: "invalid", input: "30/11/2026", ok: false},
		{name: "invalid rfc3339", input: "2026-13-40T10:00:00Z", ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseDate(tt.input)
			if tt.ok && err != nil {
				t.Fatalf("parseDate(%q) error: %v", tt.input, err)
			}
			if !tt.ok {
				if err == nil || !strings.Contains(err.Error(), "invalid time") {
					t.Fatalf("parseDate(%q) error = %v", tt.input, err)
				}
				return
			}
			if date := got.Format("2006-01-02"); date != tt.want {
				t.Fatalf("parseDate(%q) = %s, want %s", tt.input, date, tt.want)
			}
		})
	}
}

func TestParseRange(t *testing.T) {
	tests := []struct {
		name    string
		from    string
		to      string
		wantErr string
	}{
		{name: "valid", from: "2026-11-01", to: "2026-11-30"},
		{name: "same day", from: "2026-11-30", to: "2026-11-30"},
		{name: "timestamp inputs", from: "2026-11-01T10:00:00Z", to: "2026-11-30T10:00:00Z"},
		{name: "invalid from", from: "nope", to: "2026-11-30", wantErr: "invalid time"},
		{name: "invalid to", from: "2026-11-01", to: "nope", wantErr: "invalid time"},
		{name: "reversed", from: "2026-12-01", to: "2026-11-30", wantErr: "from must be before to"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			from, to, err := parseRange(tt.from, tt.to)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("parseRange() error = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(from) != 10 || len(to) != 10 {
				t.Fatalf("range = %q..%q", from, to)
			}
		})
	}
}

func TestParseWindow(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name        string
		since       string
		until       string
		defaultDays int
		wantFrom    string
		wantTo      string
		wantErr     string
	}{
		{name: "defaults", defaultDays: 30, wantFrom: "2026-11-01", wantTo: "2026-11-30"},
		{name: "explicit until", until: "2026-11-10", defaultDays: 7, wantFrom: "2026-11-04", wantTo: "2026-11-10"},
		{name: "explicit since", since: "2026-11-15", defaultDays: 30, wantFrom: "2026-11-15", wantTo: "2026-11-30"},
		{name: "invalid until", until: "bad", defaultDays: 7, wantErr: "invalid time"},
		{name: "invalid since", since: "bad", defaultDays: 7, wantErr: "invalid time"},
		{name: "reversed", since: "2026-12-01", until: "2026-11-01", defaultDays: 7, wantErr: "since must be before until"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			from, to, err := parseWindow(tt.since, tt.until, tt.defaultDays, now)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("parseWindow() error = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if from != tt.wantFrom || to != tt.wantTo {
				t.Fatalf("window = %q..%q, want %q..%q", from, to, tt.wantFrom, tt.wantTo)
			}
		})
	}
}

func TestPage(t *testing.T) {
	rows := []int{1, 2, 3, 4, 5}
	tests := []struct {
		name   string
		limit  int
		offset int
		max    int
		want   []int
	}{
		{name: "defaults", max: 500, want: []int{1, 2, 3, 4, 5}},
		{name: "limit", limit: 2, max: 500, want: []int{1, 2}},
		{name: "offset", limit: 2, offset: 2, max: 500, want: []int{3, 4}},
		{name: "negative offset", limit: 2, offset: -5, max: 500, want: []int{1, 2}},
		{name: "offset past end", offset: 99, max: 500, want: nil},
		{name: "limit capped", limit: 10, max: 3, want: []int{1, 2, 3}},
		{name: "tail", limit: 2, offset: 4, max: 500, want: []int{5}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := page(rows, tt.limit, tt.offset, tt.max)
			if len(got) != len(tt.want) {
				t.Fatalf("page() = %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("page() = %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestCountsAndSnapshotError(t *testing.T) {
	snap := &zepp.Snapshot{
		Dailies:   []zepp.Daily{{Date: "2026-11-30"}},
		Sleep:     []zepp.Sleep{{Date: "2026-11-30"}},
		HeartRate: []zepp.HeartRate{{Date: "2026-11-30"}},
		Workouts:  []zepp.Workout{{ID: "w1"}},
		Body:      []zepp.Body{{Date: "2026-11-30"}},
	}
	got := counts(snap)
	want := map[string]int{"daily": 1, "sleep": 1, "heart_rate": 1, "workouts": 1, "body": 1}
	for key, value := range want {
		if got[key] != value {
			t.Fatalf("counts()[%q] = %d, want %d", key, got[key], value)
		}
	}

	if res, _, err := snapshotError(nil); res != nil || err != nil {
		t.Fatalf("snapshotError(nil) = %v, %v", res, err)
	}

	tests := []struct {
		name string
		err  error
		code string
	}{
		{name: "sync failure", err: context.DeadlineExceeded, code: "sync_failed"},
		{name: "unknown profile", err: errUnknownProfile{}, code: "unknown_profile"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, _, err := snapshotError(tt.err)
			if err != nil {
				t.Fatal(err)
			}
			payload := decodeToolContent(t, res)
			errObj, _ := payload["error"].(map[string]any)
			if errObj["code"] != tt.code {
				t.Fatalf("code = %v, want %s", errObj["code"], tt.code)
			}
			if errObj["hint"] == "" {
				t.Fatalf("hint missing: %v", errObj)
			}
		})
	}
}

func TestLoadWindowInvalidTimeMapsToInvalidTime(t *testing.T) {
	tests := []struct {
		name         string
		since, until string
	}{
		{name: "invalid since", since: "not-a-date"},
		{name: "invalid until", until: "not-a-date"},
		{name: "reversed window", since: "2026-12-02", until: "2026-12-01"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, _, err := loadWindow(t.Context(), nil, tt.since, tt.until, 30)
			if err == nil {
				t.Fatal("loadWindow() error = nil")
			}
			res, _, callErr := snapshotError(err)
			if callErr != nil {
				t.Fatal(callErr)
			}
			payload := decodeToolContent(t, res)
			errObj, _ := payload["error"].(map[string]any)
			if errObj["code"] != "invalid_time" {
				t.Fatalf("code = %v, want invalid_time", errObj["code"])
			}
		})
	}
}

type errUnknownProfile struct{}

func (errUnknownProfile) Error() string { return "unknown profile \"ghost\": call setup_credentials" }

func TestFilterSnapshotAndDailies(t *testing.T) {
	snap := &zepp.Snapshot{
		UserID: "777",
		Days:   30,
		Dailies: []zepp.Daily{
			{Date: "2026-11-01"},
			{Date: "2026-11-15"},
			{Date: "2026-12-01"},
		},
		Sleep:     []zepp.Sleep{{Date: "2026-11-10"}, {Date: "2026-12-10"}},
		HeartRate: []zepp.HeartRate{{Date: "2026-11-10"}},
		Body:      []zepp.Body{{Date: "2026-11-20"}, {Date: "2026-12-20"}},
	}
	filtered := filterSnapshot(snap, "2026-11-01", "2026-11-30")
	if filtered.UserID != "777" || filtered.Days != 30 {
		t.Fatalf("metadata = %+v", filtered)
	}
	if len(filtered.Dailies) != 2 || len(filtered.Sleep) != 1 || len(filtered.Body) != 1 {
		t.Fatalf("filtered = %+v", filtered)
	}
	if len(filtered.HeartRate) != 0 {
		t.Fatalf("heart rate should be filtered out: %+v", filtered.HeartRate)
	}

	dailies := filterDailies(snap.Dailies, "2026-11-01", "2026-11-30")
	if len(dailies) != 2 || dailies[0].Date != "2026-11-15" || dailies[1].Date != "2026-11-01" {
		t.Fatalf("dailies = %+v", dailies)
	}
}

func TestProfileRegionAndRecoveryMetric(t *testing.T) {
	s := api.NewWithConfig(nil, &config.Config{Region: "eu"})
	if got := profileRegion(s); got != "eu" {
		t.Fatalf("profileRegion() = %q", got)
	}
	tests := []struct {
		metric string
		want   bool
	}{
		{metric: "readiness_score", want: true},
		{metric: "hrv_rmssd_ms", want: true},
		{metric: "hrv_sdnn_ms", want: true},
		{metric: "respiratory_rate", want: true},
		{metric: "body_charge", want: true},
		{metric: "all", want: false},
		{metric: "steps", want: false},
		{metric: "", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.metric, func(t *testing.T) {
			if got := validRecoveryMetric(tt.metric); got != tt.want {
				t.Fatalf("validRecoveryMetric(%q) = %v, want %v", tt.metric, got, tt.want)
			}
		})
	}
}

func TestToolValidationErrors(t *testing.T) {
	cs := openToolSession(t, "")
	tests := []struct {
		name string
		tool string
		args map[string]any
		code string
	}{
		{name: "unknown trend metric", tool: "get_trend", args: map[string]any{"metric": "bogus"}, code: "invalid_metric"},
		{name: "unknown recovery metric", tool: "get_recovery_trend", args: map[string]any{"metric": "bogus"}, code: "invalid_metric"},
		{name: "invalid sleep since", tool: "get_sleep", args: map[string]any{"since": "yesterday"}, code: "invalid_time"},
		{name: "invalid heart until", tool: "get_heart_rate", args: map[string]any{"until": "tomorrow"}, code: "invalid_time"},
		{name: "invalid workout range", tool: "list_workouts", args: map[string]any{"since": "2026-12-01", "until": "2026-11-01"}, code: "invalid_time"},
		{name: "compare invalid first range", tool: "compare_periods", args: map[string]any{"from1": "bad", "to1": "2026-11-30", "from2": "2026-11-01", "to2": "2026-11-30"}, code: "invalid_time"},
		{name: "compare invalid second range", tool: "compare_periods", args: map[string]any{"from1": "2026-11-01", "to1": "2026-11-30", "from2": "2026-11-01", "to2": "bad"}, code: "invalid_time"},
		{name: "invalid export dataset", tool: "export_data", args: map[string]any{"dataset": "unknown"}, code: "invalid_dataset"},
		{name: "health events empty type", tool: "get_health_events", args: map[string]any{"event_type": ""}, code: "event_required"},
		{name: "health events blank type", tool: "get_health_events", args: map[string]any{"event_type": "  "}, code: "event_required"},
		{name: "detail empty track", tool: "get_workout_detail", args: map[string]any{"track_id": ""}, code: "track_required"},
		{name: "analytics empty track", tool: "get_workout_analytics", args: map[string]any{"track_id": ""}, code: "track_required"},
		{name: "track empty track", tool: "get_workout_track", args: map[string]any{"track_id": ""}, code: "track_required"},
		{name: "gpx empty track", tool: "export_workout_gpx", args: map[string]any{"track_id": ""}, code: "track_required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload := callToolError(t, cs, tt.tool, tt.args)
			errObj, _ := payload["error"].(map[string]any)
			if errObj["code"] != tt.code {
				t.Fatalf("code = %v, want %s (payload %v)", errObj["code"], tt.code, payload)
			}
			if msg, _ := errObj["message"].(string); msg == "" {
				t.Fatalf("empty message: %v", payload)
			}
		})
	}
}

func TestToolSnapshotErrorsWithoutCredentials(t *testing.T) {
	cs := openToolSession(t, "")
	tests := []struct {
		name string
		tool string
		args map[string]any
	}{
		{name: "profile", tool: "get_profile"},
		{name: "daily", tool: "get_daily_summary"},
		{name: "trend", tool: "get_trend", args: map[string]any{"metric": "steps"}},
		{name: "raw", tool: "get_raw_collection", args: map[string]any{"collection": "band"}},
		{name: "refresh", tool: "refresh_sync"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload := callToolError(t, cs, tt.tool, tt.args)
			errObj, _ := payload["error"].(map[string]any)
			if errObj["code"] != "unknown_profile" {
				t.Fatalf("code = %v (payload %v)", errObj["code"], payload)
			}
			if errObj["hint"] == "" {
				t.Fatalf("hint missing: %v", payload)
			}
		})
	}
}

func TestToolSnapshotErrorPropagatesUpstreamFailure(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	defer upstream.Close()
	cs := openToolSession(t, upstream.URL, "token-1")
	payload := callToolError(t, cs, "get_profile", nil)
	errObj, _ := payload["error"].(map[string]any)
	if errObj["code"] != "sync_failed" {
		t.Fatalf("code = %v, want sync_failed", errObj["code"])
	}
	msg, _ := errObj["message"].(string)
	if !strings.Contains(msg, "apptoken rejected") || strings.Contains(msg, "token-1") {
		t.Fatalf("message = %q", msg)
	}
}

func TestToolPostSetupErrors(t *testing.T) {
	upstream := fakeZepp(t)
	defer upstream.Close()
	cs := openToolSession(t, upstream.URL)
	callJSON(t, cs, "setup_credentials", map[string]any{"apptoken": "token-1"})
	tests := []struct {
		name string
		tool string
		args map[string]any
		code string
	}{
		{name: "unknown collection", tool: "get_raw_collection", args: map[string]any{"collection": "nope"}, code: "unknown_collection"},
		{name: "invalid format", tool: "export_data", args: map[string]any{"dataset": "daily", "format": "xml"}, code: "invalid_format"},
		{name: "unknown dataset after setup", tool: "export_data", args: map[string]any{"dataset": "nope"}, code: "invalid_dataset"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload := callToolError(t, cs, tt.tool, tt.args)
			errObj, _ := payload["error"].(map[string]any)
			if errObj["code"] != tt.code {
				t.Fatalf("code = %v, want %s", errObj["code"], tt.code)
			}
		})
	}

	raw := callJSON(t, cs, "get_raw_collection", map[string]any{"collection": "band"})
	if raw["count"].(float64) == 0 {
		t.Fatalf("raw band = %v", raw)
	}
	jsonExport := callJSON(t, cs, "export_data", map[string]any{"dataset": "body", "format": "json", "limit": 1})
	if jsonExport["format"] != "json" || jsonExport["count"].(float64) != 1 {
		t.Fatalf("json export = %v", jsonExport)
	}
}

func openToolSession(t *testing.T, upstream string, token ...string) *mcp.ClientSession {
	t.Helper()
	t.Setenv("ZEPP_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("ZEPP_API_BASE", upstream)
	t.Setenv("ZEPP_WEIGHT_API", upstream)
	t.Setenv("ZEPP_TIMEZONE", "UTC")
	if len(token) > 0 {
		t.Setenv("ZEPP_APPTOKEN", token[0])
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	server := api.NewWithConfig(mcp.NewServer(&mcp.Implementation{Name: "test", Version: "test"}, nil), cfg)
	RegisterAll(server)
	st, ct := mcp.NewInMemoryTransports()
	if _, err := server.MCP().Connect(context.Background(), st, nil); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "test"}, nil)
	cs, err := client.Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func callToolError(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError {
		t.Fatalf("%s should fail: %s", name, contentText(res))
	}
	return decodeToolContent(t, res)
}

func decodeToolContent(t *testing.T, res *mcp.CallToolResult) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(contentText(res)), &out); err != nil {
		t.Fatalf("content = %q: %v", contentText(res), err)
	}
	return out
}
