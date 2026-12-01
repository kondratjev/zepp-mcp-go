package tools

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kondratjev/zepp-mcp-go/internal/api"
	"github.com/kondratjev/zepp-mcp-go/internal/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var allToolNames = []string{
	"check_auth_status", "setup_credentials", "get_profile", "get_daily_summary",
	"get_sleep", "get_heart_rate", "list_workouts", "get_workout_detail", "get_workout_analytics",
	"list_devices", "get_workout_track", "export_workout_gpx",
	"get_stress", "get_training_load", "get_sport_load", "get_vo2_max",
	"get_readiness", "get_hrv", "get_respiratory_rate", "get_body_charge",
	"get_sleep_breathing", "get_daily_health",
	"get_spo2", "get_pai", "get_skin_temperature", "get_health_events",
	"get_body_measurements", "get_body_composition_summary", "get_trend", "get_recovery_trend", "compare_periods", "get_raw_collection",
	"refresh_sync", "export_data",
}

func TestToolsListAndReads(t *testing.T) {
	srv := fakeZepp(t)
	defer srv.Close()
	t.Setenv("ZEPP_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("ZEPP_API_BASE", srv.URL)
	t.Setenv("ZEPP_WEIGHT_API", srv.URL)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	server := api.NewWithConfig(mcp.NewServer(&mcp.Implementation{Name: "test", Version: "test"}, nil), cfg)
	RegisterAll(server)
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	if _, err := server.MCP().Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "test"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()

	list, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tools) != len(allToolNames) {
		t.Fatalf("tool count = %d", len(list.Tools))
	}
	names := map[string]bool{}
	for _, tool := range list.Tools {
		names[tool.Name] = true
		if tool.Name != "setup_credentials" && (tool.Annotations == nil || !tool.Annotations.ReadOnlyHint) {
			t.Fatalf("%s not read-only", tool.Name)
		}
	}
	for _, name := range allToolNames {
		if !names[name] {
			t.Fatalf("missing tool %s", name)
		}
	}

	setup := callJSON(t, cs, "setup_credentials", map[string]any{"apptoken": "token-1"})
	if setup["user_id"] != "777" {
		t.Fatalf("setup = %v", setup)
	}
	status := callJSON(t, cs, "check_auth_status", map[string]any{})
	if status["configured"] != true || status["token_present"] != true {
		t.Fatalf("status = %v", status)
	}
	daily := callJSON(t, cs, "get_daily_summary", map[string]any{})
	if daily["count"].(float64) != 1 {
		t.Fatalf("daily = %v", daily)
	}
	trend := callJSON(t, cs, "get_trend", map[string]any{"metric": "steps"})
	if trend["trend"].(map[string]any)["count"].(float64) != 1 {
		t.Fatalf("trend = %v", trend)
	}
	raw := callJSON(t, cs, "get_raw_collection", map[string]any{"collection": "band"})
	if raw["collection"] != "band" {
		t.Fatalf("raw = %v", raw)
	}
	export := callJSON(t, cs, "export_data", map[string]any{"dataset": "daily", "format": "csv"})
	if export["content"] == "" {
		t.Fatalf("export = %v", export)
	}
	stress := callJSON(t, cs, "get_stress", map[string]any{})
	if stress["count"].(float64) != 1 {
		t.Fatalf("stress = %v", stress)
	}
	readiness := callJSON(t, cs, "get_readiness", map[string]any{})
	if readiness["count"].(float64) != 1 || firstRow(t, readiness, "readiness")["readiness_score"].(float64) != 80 {
		t.Fatalf("readiness = %v", readiness)
	}
	recovery := callJSON(t, cs, "get_recovery_trend", map[string]any{})
	trends, _ := recovery["trends"].(map[string]any)
	readinessTrend, _ := trends["readiness_score"].(map[string]any)
	if recovery["count"].(float64) != 5 || len(trends) != 5 || readinessTrend["last"].(float64) != 80 {
		t.Fatalf("recovery = %v", recovery)
	}
	bodySummary := callJSON(t, cs, "get_body_composition_summary", map[string]any{})
	bodyLatest, _ := bodySummary["latest"].(map[string]any)
	bodyAverages, _ := bodySummary["averages"].(map[string]any)
	bodyChange, _ := bodySummary["change"].(map[string]any)
	if bodySummary["count"].(float64) != 2 || bodyLatest["weight_kg"].(float64) != 80 || bodyLatest["fat_mass_kg"].(float64) != 20 {
		t.Fatalf("body summary = %v", bodySummary)
	}
	if bodyAverages["bmr"].(float64) != 1725 || bodyChange["bmr"].(float64) != -50 || bodyChange["visceral_fat"].(float64) != -1 {
		t.Fatalf("body summary averages/change = %v / %v", bodyAverages, bodyChange)
	}
	hrv := callJSON(t, cs, "get_hrv", map[string]any{})
	if hrv["count"].(float64) != 1 || firstRow(t, hrv, "hrv")["rmssd_avg_ms"].(float64) != 42.5 {
		t.Fatalf("hrv = %v", hrv)
	}
	respiratory := callJSON(t, cs, "get_respiratory_rate", map[string]any{})
	if respiratory["count"].(float64) != 1 || firstRow(t, respiratory, "respiratory_rate")["min_breaths_per_minute"].(float64) != 14 {
		t.Fatalf("respiratory = %v", respiratory)
	}
	charge := callJSON(t, cs, "get_body_charge", map[string]any{})
	if charge["count"].(float64) != 1 || firstRow(t, charge, "body_charge")["avg"].(float64) != 70 {
		t.Fatalf("charge = %v", charge)
	}
	breathing := callJSON(t, cs, "get_sleep_breathing", map[string]any{})
	if breathing["count"].(float64) != 1 || firstRow(t, breathing, "nights")["odi_events_per_hour"].(float64) != 12.5 {
		t.Fatalf("breathing = %v", breathing)
	}
	health := callJSON(t, cs, "get_daily_health", map[string]any{})
	healthRow := firstRow(t, health, "daily_health")
	if health["count"].(float64) != 1 || healthRow["steps"].(float64) != 8000 || healthRow["calorie_goal_met"] != true {
		t.Fatalf("health = %v", health)
	}
	if spo2 := callJSON(t, cs, "get_spo2", map[string]any{}); spo2["count"].(float64) != 1 {
		t.Fatalf("spo2 = %v", spo2)
	}
	if pai := callJSON(t, cs, "get_pai", map[string]any{}); pai["count"].(float64) != 1 {
		t.Fatalf("pai = %v", pai)
	}
	if temp := callJSON(t, cs, "get_skin_temperature", map[string]any{}); temp["count"].(float64) != 1 {
		t.Fatalf("temperature = %v", temp)
	}
	if events := callJSON(t, cs, "get_health_events", map[string]any{"event_type": "RespiratoryRate", "sub_type": "real_data"}); events["count"].(float64) != 1 {
		t.Fatalf("events = %v", events)
	}
	devices := callJSON(t, cs, "list_devices", map[string]any{})
	deviceJSON, _ := json.Marshal(devices)
	if devices["count"].(float64) != 1 || strings.Contains(string(deviceJSON), "auth_key") {
		t.Fatalf("devices = %s", deviceJSON)
	}
	track := callJSON(t, cs, "get_workout_track", map[string]any{"track_id": "1756000000"})
	if track["has_gps"] != true || track["count"].(float64) != 3 {
		t.Fatalf("track = %v", track)
	}
	gpx := callJSON(t, cs, "export_workout_gpx", map[string]any{"track_id": "1756000000"})
	if !strings.Contains(gpx["content"].(string), "<trkpt") {
		t.Fatalf("gpx = %v", gpx)
	}
	analytics := callJSON(t, cs, "get_workout_analytics", map[string]any{"track_id": "1756000000", "split_meters": 1000})
	if splits, ok := analytics["splits"].([]any); !ok || len(splits) != 2 {
		t.Fatalf("analytics = %v", analytics)
	}
}

func firstRow(t *testing.T, payload map[string]any, key string) map[string]any {
	t.Helper()
	rows, ok := payload[key].([]any)
	if !ok || len(rows) == 0 {
		t.Fatalf("%s is empty: %v", key, payload)
	}
	row, ok := rows[0].(map[string]any)
	if !ok {
		t.Fatalf("%s row = %T", key, rows[0])
	}
	return row
}

func callJSON(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError {
		t.Fatalf("%s error: %s", name, contentText(res))
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(contentText(res)), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func contentText(res *mcp.CallToolResult) string {
	for _, c := range res.Content {
		if text, ok := c.(*mcp.TextContent); ok {
			return text.Text
		}
	}
	return ""
}

func fakeZepp(t *testing.T) *httptest.Server {
	t.Helper()
	now := time.Now()
	today := now.Format("2006-01-02")
	summary, _ := json.Marshal(map[string]any{"stp": map[string]any{"ttl": 1000, "dis": 700, "cal": 30}})
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("apptoken") != "token-1" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v1/data/band_data.json":
			if r.URL.Query().Get("query_type") == "detail" {
				writeJSON(w, map[string]any{"data": []any{}})
				return
			}
			writeJSON(w, map[string]any{"data": []any{map[string]any{"uid": "777", "date_time": today, "summary": base64.StdEncoding.EncodeToString(summary)}}})
		case "/v1/sport/run/history.json":
			writeJSON(w, map[string]any{"data": map[string]any{"summary": []any{}}})
		case "/users/777/members/-1/weightRecords":
			writeJSON(w, map[string]any{"items": []any{
				map[string]any{"generatedTime": now.AddDate(0, 0, -30).UnixMilli(), "summary": map[string]any{
					"weight": 82, "bmi": 26, "fatRate": 27, "muscleRate": 55, "bodyWaterRate": 50,
					"boneMass": 3.1, "visceralFat": 10, "metabolism": 1750, "muscleAge": 40,
				}},
				map[string]any{"generatedTime": now.UnixMilli(), "summary": map[string]any{
					"weight": 80, "bmi": 25.4, "fatRate": 25, "muscleRate": 56, "bodyWaterRate": 51,
					"boneMass": 3, "visceralFat": 9, "metabolism": 1700, "muscleAge": 35,
				}},
			}})
		case "/users/777/devices":
			writeJSON(w, map[string]any{"items": []any{map[string]any{"macAddress": "AA:BB", "deviceName": "Amazfit", "model": "GTR", "activeStatus": true, "additionalInfo": `{"sn":"SN1","productVersion":"1.2","auth_key":"secret"}`}}})
		case "/v1/sport/run/detail.json":
			writeJSON(w, map[string]any{"data": map[string]any{
				"time": "0;10;10", "distance": "0;1000;2000", "longitude_latitude": "0,0;100,100;100,100", "altitude": "0;100000;100000",
				"heart_rate": "0,100;10,5", "gait": "0,1.1,170;10,0,2", "power": "0,200;10,10",
			}})
		case "/users/777/events":
			switch r.URL.Query().Get("eventType") {
			case "PaiHealthInfo":
				writeJSON(w, map[string]any{"items": []any{map[string]any{"timestamp": time.Now().UnixMilli(), "date": today, "dailyPai": "30", "totalPai": "80"}}})
			case "blood_oxygen":
				writeJSON(w, map[string]any{"items": []any{map[string]any{"timestamp": time.Now().UnixMilli(), "subType": "click", "extra": `{"spo2":96}`}}})
			default:
				writeJSON(w, map[string]any{"items": []any{map[string]any{"timestamp": time.Now().UnixMilli(), "avgStress": 40, "maxStress": 70, "minStress": 12}}})
			}
		case "/v2/users/me/events":
			now := time.Now().UnixMilli()
			switch r.URL.Query().Get("eventType") {
			case "readiness":
				writeJSON(w, map[string]any{"items": []any{map[string]any{"timestamp": now, "value": map[string]any{
					"timestamp": now, "rdnsScore": 80, "hrvScore": 77, "rhrScore": 79, "skinTempCalibrated": 26,
					"skinTempScore": 80, "skinTempBaseLine": 0, "sleepHRV": 42.5, "sleepRHR": 52,
				}}}})
			case "HRVRMSSD":
				writeJSON(w, map[string]any{"items": []any{map[string]any{"timestamp": now, "value": map[string]any{
					"startTime": now, "samples": []any{map[string]any{"s": 0, "hrv": 42.5}},
				}}}})
			case "hrv_sdnn":
				writeJSON(w, map[string]any{"items": []any{map[string]any{"timestamp": now, "value": map[string]any{
					"startTime": now, "samples": []any{map[string]any{"s": 0, "sdnn": 55}},
				}}}})
			case "RespiratoryRate":
				writeJSON(w, map[string]any{"items": []any{map[string]any{"timestamp": now, "value": map[string]any{
					"measurements": base64.StdEncoding.EncodeToString([]byte{14, 15}), "timeZone": []any{map[string]any{"offset": 0}},
				}}}})
			case "Charge":
				writeJSON(w, map[string]any{"items": []any{map[string]any{"timestamp": now, "value": map[string]any{
					"startTime": now, "samples": []any{map[string]any{"s": 0, "total": 70, "mental": 65, "physical": 75}},
				}}}})
			case "DailyHealth":
				writeJSON(w, map[string]any{"items": []any{map[string]any{"timestamp": now, "value": map[string]any{
					"samples": []any{map[string]any{"dateString": today, "totalSteps": 8000, "stepGoal": 10000, "totalCalories": 350, "calorieGoal": 300, "totalBurningDuration": 40, "burningDurationGoal": 30}},
				}}}})
			default:
				writeJSON(w, map[string]any{"items": []any{map[string]any{"timestamp": now, "value": map[string]any{"respiratoryRate": 14}}}})
			}
		case "/users/777/events/dateString":
			writeJSON(w, map[string]any{"items": []any{map[string]any{"timestamp": time.Now().UnixMilli(), "odi": 12.5, "odiNum": 10, "cost": 3600, "score": 80, "valid": 1}}})
		default:
			http.NotFound(w, r)
		}
	}))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
