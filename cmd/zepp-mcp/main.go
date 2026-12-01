package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/kondratjev/zepp-mcp-go/internal/api"
	"github.com/kondratjev/zepp-mcp-go/internal/tools"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var version = "dev"

const instructions = `Zepp MCP server reads activity, sleep, heart rate, workouts and body composition from the unofficial Zepp cloud.

1. SETUP: call check_auth_status. If no apptoken is saved, sign in at https://user.huami.com/privacy2/index.html, copy the apptoken cookie and call setup_credentials with it. The token persists in ~/.zepp-mcp/config.json.
2. READ: get_daily_summary, get_daily_health, get_sleep, get_sleep_breathing, get_heart_rate, get_hrv, get_respiratory_rate, get_readiness, get_body_charge, list_workouts, get_workout_detail, get_workout_analytics, list_devices, get_workout_track, export_workout_gpx, get_stress, get_training_load, get_sport_load, get_vo2_max, get_spo2, get_pai, get_skin_temperature, get_health_events, get_body_measurements, get_body_composition_summary, get_trend, get_recovery_trend, compare_periods, get_raw_collection and export_data.
3. SYNC: the first read logs in with the apptoken and downloads the configured history window (default 2200 days). Snapshots persist on disk and refresh incrementally; refresh_sync bypasses the five-minute cache.

The API is unofficial. Every tool except setup_credentials is read-only. Over HTTP, X-MCP-User selects the profile; stdio uses "default".`

func buildServer() (*api.Server, error) {
	server := mcp.NewServer(&mcp.Implementation{Name: "zepp-mcp", Version: version}, &mcp.ServerOptions{Instructions: instructions})
	s, err := api.New(server)
	if err != nil {
		return nil, err
	}
	tools.RegisterAll(s)
	return s, nil
}

func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func main() {
	ctx := context.Background()
	s, err := buildServer()
	if err != nil {
		log.Fatalf("zepp-mcp: %v", err)
	}
	if port := os.Getenv("PORT"); port != "" {
		handler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
			return s.MCP()
		}, &mcp.StreamableHTTPOptions{Stateless: true})
		mux := http.NewServeMux()
		mux.HandleFunc("/healthz", healthz)
		mux.Handle("/mcp", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if user := r.Header.Get("X-MCP-User"); user != "" {
				r = r.WithContext(api.WithUser(r.Context(), user))
			}
			handler.ServeHTTP(w, r)
		}))
		srv := &http.Server{Addr: ":" + port, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 2 * time.Minute, IdleTimeout: time.Minute}
		log.Printf("zepp-mcp listening on :%s", port)
		log.Fatal(srv.ListenAndServe())
	}
	if err := s.MCP().Run(ctx, &mcp.StdioTransport{}); err != nil {
		log.Fatalf("zepp-mcp: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
