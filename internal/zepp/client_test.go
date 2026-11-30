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
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"summary": []any{map[string]any{"trackid": "t1", "type": 1, "start_time": 1756000000, "run_time": 1800, "dis": 5000, "calorie": 400, "avg_heart_rate": 150, "te": 35, "anaerobic_te": 12, "exercise_load": 88, "rpe": 7, "VO2_max": 48, "spo2_min": 95, "spo2_max": 99}}}})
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
	w := snap.Workouts[0]
	if w.AerobicTrainingEffect != 3.5 || w.AerobicTrainingEffectBand != "improving" || w.AnaerobicTrainingEffect != 1.2 || w.AnaerobicTrainingEffectBand != "minor" {
		t.Fatalf("training effect=%+v", w)
	}
	if w.ExerciseLoad != 88 || w.RPE != 7 || w.VO2Max != 48 || w.SpO2Min != 95 || w.SpO2Max != 99 {
		t.Fatalf("workout metrics=%+v", w)
	}
	if len(snap.Body) != 1 || snap.Body[0].WeightKg != 80.5 || snap.Body[0].BodyFatPct != 18.5 {
		t.Fatalf("body=%+v", snap.Body)
	}
}

func TestDeepMetrics(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("appplatform") != "ios_phone" {
			t.Errorf("missing ios header")
		}
		switch r.URL.Path {
		case "/users/777/events":
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{map[string]any{
				"timestamp": 1756000000000, "avgStress": 40, "maxStress": 70, "minStress": 12,
				"relaxProportion": 60, "normalProportion": 30, "mediumProportion": 8, "highProportion": 2,
				"data": `[{"time":1756000000000,"value":40}]`,
			}}})
		case "/v2/users/me/events":
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{map[string]any{
				"timestamp": 1756000000000, "value": map[string]any{
					"exerciseScore": 80, "totalScore": 120, "targetScore": 100, "completionPercent": 80,
					"recoveryFactor": 1.2, "atl": 50, "ctl": 60, "tsb": -10,
					"exercisePlan": map[string]any{"heartRateLower": 120, "heartRateUpper": 150, "duration": 45, "intensity": "moderate"},
				},
			}}})
		case "/v2/watch/users/777/WatchSportStatistics/SPORT_LOAD":
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{map[string]any{
				"dayId": "2026-11-30", "currnetDayTrainLoad": 85, "wtlSum": 420,
				"wtlSumOptimalMin": 300, "wtlSumOptimalMax": 600, "wtlSumOverreaching": 1,
			}}})
		case "/v2/watch/users/777/WatchSportStatistics/VO2_MAX":
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{map[string]any{"dayId": "2026-11-30", "vo2Max": 48}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := NewClient(Credentials{AppToken: "token-1", APIBase: srv.URL, UserID: "777", Timezone: "UTC"})
	ctx := context.Background()
	stress, err := c.Stress(ctx, "2026-11-30", "2026-11-30")
	if err != nil || len(stress) != 1 || stress[0].Avg != 40 || len(stress[0].Readings) != 1 {
		t.Fatalf("stress=%+v err=%v", stress, err)
	}
	load, err := c.TrainingLoad(ctx, "2026-11-30", "2026-11-30")
	if err != nil || len(load) != 1 || load[0].ATL != 50 || load[0].PlanMinutes != 45 {
		t.Fatalf("load=%+v err=%v", load, err)
	}
	sport, err := c.SportLoad(ctx, "2026-11-30", "2026-11-30")
	if err != nil || len(sport) != 1 || sport[0].WeeklyLoad != 420 || !sport[0].Overreaching {
		t.Fatalf("sport=%+v err=%v", sport, err)
	}
	vo2, err := c.VO2Max(ctx, "2026-11-30", "2026-11-30")
	if err != nil || len(vo2) != 1 {
		t.Fatalf("vo2=%+v err=%v", vo2, err)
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
