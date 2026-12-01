package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/kondratjev/zepp-mcp-go/internal/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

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
