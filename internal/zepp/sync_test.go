package zepp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestSyncChunksBandRequests(t *testing.T) {
	var summaries atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/data/band_data.json":
			if r.URL.Query().Get("query_type") == "summary" {
				summaries.Add(1)
				_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"uid": "777", "date_time": "2026-01-01", "summary": ""}}})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{}})
		case "/v1/sport/run/history.json":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"summary": []any{}}})
		case "/users/777/members/-1/weightRecords":
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClient(Credentials{AppToken: "t", APIBase: srv.URL, WeightAPI: srv.URL, UserID: "777", Timezone: "UTC"})
	if _, err := c.Profile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Sync(context.Background(), 40); err != nil {
		t.Fatal(err)
	}
	if summaries.Load() != 3 {
		t.Fatalf("summary calls = %d, want 3 (profile + two 30-day chunks)", summaries.Load())
	}
}
