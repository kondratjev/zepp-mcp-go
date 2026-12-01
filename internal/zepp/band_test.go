package zepp

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestDiscoverUserID(t *testing.T) {
	tests := []struct {
		name    string
		payload any
		want    string
	}{
		{name: "first valid", payload: []any{map[string]any{"uid": "0"}, "skip", map[string]any{"uid": 777.0}}, want: "777"},
		{name: "missing uid", payload: []any{map[string]any{"date_time": "2026-11-30"}}},
		{name: "zero uid", payload: []any{map[string]any{"uid": "0"}}},
		{name: "map not array", payload: map[string]any{"uid": "777"}},
		{name: "nil", payload: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := discoverUserID(tt.payload); got != tt.want {
				t.Fatalf("discoverUserID() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestProfileRequiresUserID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeTestJSON(w, map[string]any{"data": []any{map[string]any{"date_time": "2026-11-30"}}})
	}))
	defer srv.Close()
	c := NewClient(Credentials{AppToken: "token-1", APIBase: srv.URL, Timezone: "UTC"})
	_, err := c.Profile(context.Background())
	if err == nil || !strings.Contains(err.Error(), "could not discover user id") {
		t.Fatalf("Profile() error = %v", err)
	}
	if strings.Contains(err.Error(), "token-1") {
		t.Fatalf("error leaked token: %v", err)
	}
}

func TestProfileUsesSuppliedUserID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeTestJSON(w, map[string]any{"data": []any{map[string]any{"date_time": "2026-11-30"}}})
	}))
	defer srv.Close()
	c := NewClient(Credentials{AppToken: "token-1", APIBase: srv.URL, UserID: "777", Timezone: "UTC"})
	profile, err := c.Profile(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if profile.UserID != "777" || profile.Region != DefaultRegion || profile.Timezone != "UTC" {
		t.Fatalf("Profile() = %+v", profile)
	}
}

func TestSyncFromClampsWindow(t *testing.T) {
	today := time.Now().In(time.UTC).Format("2006-01-02")
	tests := []struct {
		name     string
		from     time.Time
		days     int
		wantFrom string
	}{
		{name: "future clamps to today", from: time.Now().UTC().Add(24 * time.Hour), days: 7, wantFrom: today},
		{name: "incremental later than window", from: time.Now().UTC().AddDate(0, 0, -5), days: 7, wantFrom: time.Now().UTC().AddDate(0, 0, -5).Format("2006-01-02")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var summaries int
			var gotFrom string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v1/data/band_data.json":
					q := r.URL.Query()
					if q.Get("query_type") == "summary" {
						summaries++
						gotFrom = q.Get("from_date")
						writeTestJSON(w, map[string]any{"data": []any{map[string]any{"uid": "777"}}})
						return
					}
					writeTestJSON(w, map[string]any{"data": []any{}})
				case "/v1/sport/run/history.json":
					writeTestJSON(w, map[string]any{"data": map[string]any{"summary": []any{}}})
				case "/users/777/members/-1/weightRecords":
					writeTestJSON(w, map[string]any{"items": []any{}})
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			c := NewClient(Credentials{AppToken: "token-1", APIBase: srv.URL, WeightAPI: srv.URL, UserID: "777", Timezone: "UTC"})
			snap, err := c.SyncFrom(context.Background(), tt.days, tt.from)
			if err != nil {
				t.Fatal(err)
			}
			if summaries != 1 || gotFrom != tt.wantFrom {
				t.Fatalf("summary calls = %d, from = %q, want 1 / %q", summaries, gotFrom, tt.wantFrom)
			}
			if snap.Days != tt.days || snap.UserID != "777" {
				t.Fatalf("snapshot = %+v", snap)
			}
		})
	}
}

func TestSyncRequiresDiscoveredUserID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeTestJSON(w, map[string]any{"data": []any{}})
	}))
	defer srv.Close()
	c := NewClient(Credentials{AppToken: "token-1", APIBase: srv.URL, Timezone: "UTC"})
	_, err := c.SyncFrom(context.Background(), 1, time.Now().UTC())
	if err == nil || !strings.Contains(err.Error(), "could not discover user id") {
		t.Fatalf("SyncFrom() error = %v", err)
	}
}

func TestParseHeartRateFiltersInvalidSamples(t *testing.T) {
	loc := time.UTC
	payload := []any{
		map[string]any{"date_time": "2026-11-30 08:00:00", "data_hr": base64.StdEncoding.EncodeToString([]byte{0, 29, 30, 60, 240, 241, 254, 255})},
		map[string]any{"date_time": "2026-11-30", "data_hr": "not-base64"},
		map[string]any{"date_time": "bad-date", "data_hr": base64.StdEncoding.EncodeToString([]byte{60})},
		map[string]any{"date_time": "2026-11-30"},
		"skip",
	}
	got := parseHeartRate(payload, loc)
	if len(got) != 3 {
		t.Fatalf("parseHeartRate() = %+v", got)
	}
	if got[0].BPM != 30 || got[0].Minute != 2 || got[2].BPM != 240 || got[2].Minute != 4 {
		t.Fatalf("samples = %+v", got)
	}
	if got[0].Timestamp != time.Date(2026, 11, 30, 0, 2, 0, 0, time.UTC) || got[0].SampleType != "passive" {
		t.Fatalf("sample metadata = %+v", got[0])
	}
	if parseHeartRate(map[string]any{}, loc) != nil {
		t.Fatal("non-array payload should be nil")
	}
}

func TestBandRequestEncodesUser(t *testing.T) {
	var gotQuery url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		writeTestJSON(w, map[string]any{"data": []any{}})
	}))
	defer srv.Close()
	c := NewClient(Credentials{AppToken: "token-1", APIBase: srv.URL, UserID: "777"})
	if _, err := c.band(context.Background(), "summary", "2026-11-01", "2026-11-30"); err != nil {
		t.Fatal(err)
	}
	if gotQuery.Get("userid") != "777" || gotQuery.Get("device_type") != "android_phone" || gotQuery.Get("query_type") != "summary" {
		t.Fatalf("query = %v", gotQuery)
	}
}
