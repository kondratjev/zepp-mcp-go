package zepp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSyncParsesBandWorkoutAndBody(t *testing.T) {
	today := time.Now().Format("2006-01-02")
	summary, _ := json.Marshal(map[string]any{
		"stp": map[string]any{"ttl": 8123, "dis": 6200, "cal": 345},
		"slp": map[string]any{"st": 1756000000, "ed": 1756028800, "dp": 90, "lt": 210, "wk": 15, "rn": 45, "ss": 82, "rhr": 54},
	})
	hr := base64.StdEncoding.EncodeToString([]byte{60, 61, 255})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("apptoken") != "token-1" {
			t.Errorf("missing apptoken header")
		}
		switch r.URL.Path {
		case "/v1/data/band_data.json":
			if r.URL.Query().Get("query_type") == "detail" {
				_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"date_time": today, "data_hr": hr}}})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"uid": "777", "date_time": today, "summary": base64.StdEncoding.EncodeToString(summary)}}})
		case "/v1/sport/run/history.json":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"summary": []any{map[string]any{"trackid": "t1", "type": 1, "start_time": 1756000000, "run_time": 1800, "dis": 5000, "calorie": 400, "avg_heart_rate": 150}}}})
		case "/users/777/members/-1/weightRecords":
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{map[string]any{"generatedTime": 1756000000, "summary": map[string]any{"weight": 80.5, "bmi": 24.2, "fatRate": 18.5, "muscleRate": 40, "bodyWaterRate": 55, "boneMass": 3.2, "visceralFat": 8, "metabolism": 1700, "muscleAge": 30}}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClient(Credentials{AppToken: "token-1", APIBase: srv.URL, WeightAPI: srv.URL, Timezone: "UTC"})
	p, err := c.Profile(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if p.UserID != "777" {
		t.Fatalf("uid=%s", p.UserID)
	}
	snap, err := c.Sync(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Dailies) != 1 || snap.Dailies[0].Steps != 8123 || snap.Dailies[0].DistanceM != 6200 {
		t.Fatalf("dailies=%+v", snap.Dailies)
	}
	if len(snap.Sleep) != 1 || snap.Sleep[0].REMMinutes != 45 || snap.Sleep[0].RestingHR != 54 {
		t.Fatalf("sleep=%+v", snap.Sleep)
	}
	if len(snap.HeartRate) != 2 || snap.HeartRate[0].BPM != 60 {
		t.Fatalf("hr=%+v", snap.HeartRate)
	}
	if len(snap.Workouts) != 1 || snap.Workouts[0].Type != "run" || snap.Workouts[0].DurationMin != 30 {
		t.Fatalf("workouts=%+v", snap.Workouts)
	}
	if len(snap.Body) != 1 || snap.Body[0].WeightKg != 80.5 || snap.Body[0].BodyFatPct != 18.5 {
		t.Fatalf("body=%+v", snap.Body)
	}
}

func TestSyncParsesKeyValueSummary(t *testing.T) {
	m := parseKeyValues("stp={ttl=100 dis=200 cal=30} slp={rhr=50 dp=10}")
	stp, _ := m["stp"].(map[string]any)
	if stp == nil || number(stp["ttl"]) != 100 {
		t.Fatalf("summary=%#v", m)
	}
}

func TestParseErrorsDoNotLeakToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad", http.StatusUnauthorized)
	}))
	defer srv.Close()
	c := NewClient(Credentials{AppToken: "secret-token", APIBase: srv.URL, WeightAPI: srv.URL})
	_, err := c.Profile(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
	if got := err.Error(); contains(got, "secret-token") || contains(got, srv.URL) {
		t.Fatalf("leaked token/url: %s", got)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
