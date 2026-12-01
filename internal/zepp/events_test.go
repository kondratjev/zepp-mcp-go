package zepp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"testing"
	"time"
)

func TestDayRange(t *testing.T) {
	c := NewClient(Credentials{})
	tests := []struct {
		name string
		from string
		to   string
		ok   bool
	}{
		{name: "one day", from: "2026-11-30", to: "2026-11-30", ok: true},
		{name: "invalid from", from: "bad", to: "2026-11-30"},
		{name: "invalid to", from: "2026-11-30", to: "bad"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start, end, err := c.dayRange(tt.from, tt.to)
			if (err == nil) != tt.ok {
				t.Fatalf("dayRange() err = %v, want ok=%v", err, tt.ok)
			}
			if tt.ok {
				if end-start != 24*time.Hour.Milliseconds()-1 {
					t.Fatalf("range = %d..%d", start, end)
				}
				if time.UnixMilli(start).In(c.loc).Format("2006-01-02") != tt.from {
					t.Fatalf("start date = %v", time.UnixMilli(start).In(c.loc))
				}
			}
		})
	}
}

func TestSentinelAndExtraMap(t *testing.T) {
	tests := []struct {
		name string
		in   any
		want int
		ok   bool
	}{
		{name: "value", in: 12.0, want: 12, ok: true},
		{name: "zero", in: 0.0, ok: true},
		{name: "unknown 255", in: 255.0},
		{name: "unknown -10", in: -10.0},
		{name: "nil", in: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := sentinel(tt.in)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("sentinel(%v) = %d, %v, want %d, %v", tt.in, got, ok, tt.want, tt.ok)
			}
		})
	}
	if got := extraMap(`{"spo2":96}`); got["spo2"] != 96.0 {
		t.Fatalf("extraMap(string) = %v", got)
	}
	if got := extraMap("bad"); len(got) != 0 {
		t.Fatalf("extraMap(invalid) = %v", got)
	}
}

func TestStressSkipsInvalidRowsAndSorts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("eventType") != "all_day_stress" {
			t.Errorf("eventType = %q", r.URL.Query().Get("eventType"))
		}
		writeTestJSON(w, map[string]any{"items": []any{
			map[string]any{"timestamp": "2026-11-30T10:00:00Z", "avgStress": "40", "maxStress": 70, "minStress": 10, "relaxProportion": 50, "data": `[{"time":"2026-11-30T10:05:00Z","value":42}]`},
			map[string]any{"timestamp": "2026-11-30T12:00:00Z", "avgStress": 60, "data": "not-json"},
			map[string]any{"avgStress": 99},
			"skip",
		}})
	}))
	defer srv.Close()
	c := NewClient(Credentials{AppToken: "token-1", APIBase: srv.URL, UserID: "777", Timezone: "UTC"})
	rows, err := c.Stress(context.Background(), "2026-11-30", "2026-11-30")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || !rows[0].Timestamp.After(rows[1].Timestamp) {
		t.Fatalf("rows = %+v", rows)
	}
	if rows[1].Avg != 40 || rows[1].Max != 70 || rows[1].RelaxedPct != 50 || len(rows[1].Readings) != 1 || rows[1].Readings[0].Value != 42 {
		t.Fatalf("first row = %+v", rows[1])
	}
}

func TestTrainingLoadHandlesMissingValues(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeTestJSON(w, map[string]any{"items": []any{
			map[string]any{"timestamp": "2026-11-30T10:00:00Z"},
			map[string]any{"timestamp": "2026-11-30T12:00:00Z", "value": map[string]any{"atl": 50, "exercisePlan": map[string]any{"duration": 30}}},
		}})
	}))
	defer srv.Close()
	c := NewClient(Credentials{AppToken: "token-1", APIBase: srv.URL, UserID: "777", Timezone: "UTC"})
	rows, err := c.TrainingLoad(context.Background(), "2026-11-30", "2026-11-30")
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows = %+v, err = %v", rows, err)
	}
	if rows[0].ATL != 50 || rows[0].PlanMinutes != 30 || rows[1].ATL != 0 {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestSportLoadDerivesFields(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeTestJSON(w, map[string]any{"items": []any{
			map[string]any{"dayId": "2026-11-29", "currnetDayTrainLoad": 20, "wtlSumOverreaching": 0},
			map[string]any{"dayId": "2026-11-30", "currnetDayTrainLoad": 30, "wtlSum": 90, "wtlSumOptimalMin": 80, "wtlSumOptimalMax": 100, "wtlSumOverreaching": 1},
		}})
	}))
	defer srv.Close()
	c := NewClient(Credentials{AppToken: "token-1", APIBase: srv.URL, UserID: "777"})
	rows, err := c.SportLoad(context.Background(), "2026-11-29", "2026-11-30")
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows = %+v, err = %v", rows, err)
	}
	if rows[0].Date != "2026-11-30" || !rows[0].Overreaching || rows[0].OptimalMax != 100 || rows[1].Overreaching {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestHealthEventsVersionsAndLimits(t *testing.T) {
	tests := []struct {
		name      string
		version   string
		subType   string
		limit     int
		wantPath  string
		wantUser  string
		wantLimit string
	}{
		{name: "v1 default limit", version: "v1", limit: 0, wantPath: "/users/777/events", wantUser: "777", wantLimit: "200"},
		{name: "v1 with subType", version: "v1", subType: "sleep", limit: 50, wantPath: "/users/777/events", wantUser: "777", wantLimit: "50"},
		{name: "v2 over limit", version: "v2", limit: 5000, wantPath: "/v2/users/me/events", wantLimit: "200"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got url.Values
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tt.wantPath {
					t.Errorf("path = %q, want %q", r.URL.Path, tt.wantPath)
				}
				got = r.URL.Query()
				writeTestJSON(w, map[string]any{"items": []any{
					map[string]any{"timestamp": "2026-11-30T10:00:00Z", "id": "a"},
					map[string]any{"timestamp": "2026-11-30T12:00:00Z", "id": "b"},
				}})
			}))
			defer srv.Close()
			c := NewClient(Credentials{AppToken: "token-1", APIBase: srv.URL, UserID: "777", Timezone: "UTC"})
			rows, err := c.HealthEvents(context.Background(), "readiness", tt.subType, "2026-11-30", "2026-11-30", tt.version, tt.limit)
			if err != nil || len(rows) != 2 {
				t.Fatalf("rows = %+v, err = %v", rows, err)
			}
			if got.Get("limit") != tt.wantLimit || got.Get("userId") != tt.wantUser || got.Get("subType") != tt.subType || got.Get("reverse") != "1" {
				t.Fatalf("query = %v", got)
			}
			if rows[0]["id"] != "b" {
				t.Fatalf("rows not sorted desc: %v", rows)
			}
		})
	}
}

func TestHealthEventsPropagatesError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "forbidden", http.StatusForbidden)
	}))
	defer srv.Close()
	c := NewClient(Credentials{AppToken: "token-1", APIBase: srv.URL, UserID: "777"})
	_, err := c.HealthEvents(context.Background(), "readiness", "", "2026-11-30", "2026-11-30", "v2", 10)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusForbidden {
		t.Fatalf("error = %v", err)
	}
}

func TestSpO2ParsesExtraAndSkipsZeroTimestamp(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeTestJSON(w, map[string]any{"items": []any{
			map[string]any{"timestamp": "2026-11-30T10:00:00Z", "subType": "night", "extra": `{"spo2":95,"spo2_decrease":2.5}`, "odiNum": 3, "score": 80},
			map[string]any{"timestamp": "2026-11-30T11:00:00Z", "spo2": 97},
			map[string]any{"timestamp": 0, "spo2": 90},
		}})
	}))
	defer srv.Close()
	c := NewClient(Credentials{AppToken: "token-1", APIBase: srv.URL, UserID: "777", Timezone: "UTC"})
	rows, err := c.SpO2(context.Background(), "2026-11-30", "2026-11-30")
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows = %+v, err = %v", rows, err)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Timestamp.Before(rows[j].Timestamp) })
	if rows[0].Spo2Pct != 95 || rows[0].DecreasePct != 2.5 || rows[0].ODICount != 3 || rows[0].SubType != "night" {
		t.Fatalf("row = %+v", rows[0])
	}
	if rows[1].Spo2Pct != 97 {
		t.Fatalf("fallback spo2 = %+v", rows[1])
	}
}

func TestPAIParsesActivityScoresAndDate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeTestJSON(w, map[string]any{"items": []any{
			map[string]any{"timestamp": "2026-11-30T10:00:00Z", "dailyPai": 30, "totalPai": 80, "activityScores": `[{"x":1},{"x":2}]`, "maxHr": 160},
			map[string]any{"timestamp": "2026-11-29T10:00:00Z", "date": "2026-11-29", "dailyPai": 10, "activityScores": "bad"},
		}})
	}))
	defer srv.Close()
	c := NewClient(Credentials{AppToken: "token-1", APIBase: srv.URL, UserID: "777", Timezone: "UTC"})
	rows, err := c.PAI(context.Background(), "2026-11-29", "2026-11-30")
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows = %+v, err = %v", rows, err)
	}
	if rows[0].Activities != 2 || rows[0].Date != "2026-11-30" || rows[0].MaxHR != 160 {
		t.Fatalf("row = %+v", rows[0])
	}
	if rows[1].Activities != 0 || rows[1].Date != "2026-11-29" {
		t.Fatalf("row = %+v", rows[1])
	}
}

func TestSkinTemperatureSentinels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("subType") != "watch_score" {
			t.Errorf("subType = %q", r.URL.Query().Get("subType"))
		}
		writeTestJSON(w, map[string]any{"items": []any{
			map[string]any{"timestamp": "2026-11-30T10:00:00Z", "value": map[string]any{"skinTempCalibrated": 150, "skinTempScore": 255, "skinTempBaseLine": -10, "deviceId": "d1"}},
			map[string]any{"timestamp": "2026-11-29T10:00:00Z", "value": map[string]any{"skinTempCalibrated": 255, "skinTempScore": 0, "skinTempBaseLine": 10}},
			map[string]any{"timestamp": 0, "value": map[string]any{"skinTempCalibrated": 10}},
		}})
	}))
	defer srv.Close()
	c := NewClient(Credentials{AppToken: "token-1", APIBase: srv.URL, UserID: "777", Timezone: "UTC"})
	rows, err := c.SkinTemperature(context.Background(), "2026-11-29", "2026-11-30")
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows = %+v, err = %v", rows, err)
	}
	first, second := rows[0], rows[1]
	if first.DeltaC == nil || *first.DeltaC != 1.5 || first.Score != nil || first.Baseline != nil || first.DeviceID != "d1" {
		t.Fatalf("first = %+v", first)
	}
	if second.DeltaC != nil || second.Score == nil || *second.Score != 0 || second.Baseline == nil || *second.Baseline != 10 {
		t.Fatalf("second = %+v", second)
	}
}
