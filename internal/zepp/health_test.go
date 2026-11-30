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

func TestHealthSentinelsAndPartialHRV(t *testing.T) {
	now := time.Now().UnixMilli()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/users/me/events" {
			http.NotFound(w, r)
			return
		}
		switch r.URL.Query().Get("eventType") {
		case "readiness":
			writeTestJSON(w, map[string]any{"items": []any{map[string]any{"timestamp": now, "value": map[string]any{
				"timestamp": now, "rdnsScore": 255, "skinTempCalibrated": -5, "sleepHRV": 48,
			}}}})
		case "HRVRMSSD":
			writeTestJSON(w, map[string]any{"items": []any{map[string]any{"timestamp": now, "value": map[string]any{
				"startTime": now, "samples": []any{map[string]any{"s": 0, "hrv": 41}},
			}}}})
		case "hrv_sdnn":
			http.Error(w, "unavailable", http.StatusInternalServerError)
		case "RespiratoryRate":
			writeTestJSON(w, map[string]any{"items": []any{map[string]any{"timestamp": now, "value": map[string]any{
				"measurements": base64.StdEncoding.EncodeToString([]byte{0, 14, 255}),
			}}}})
		case "Charge":
			writeTestJSON(w, map[string]any{"items": []any{map[string]any{"timestamp": now, "value": map[string]any{
				"startTime": now, "samples": []any{map[string]any{"s": 0, "total": 255}},
			}}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := NewClient(Credentials{AppToken: "token", APIBase: srv.URL, UserID: "777", Timezone: "UTC"})

	readiness, err := c.Readiness(context.Background(), time.Now().Format("2006-01-02"), time.Now().Format("2006-01-02"))
	if err != nil {
		t.Fatal(err)
	}
	if len(readiness) != 1 || readiness[0].Score != nil || readiness[0].SkinTempOffsetRaw == nil || *readiness[0].SkinTempOffsetRaw != -5 {
		t.Fatalf("readiness = %+v", readiness)
	}
	hrv, err := c.HRV(context.Background(), time.Now().Format("2006-01-02"), time.Now().Format("2006-01-02"))
	if err != nil {
		t.Fatal(err)
	}
	if len(hrv) != 1 || hrv[0].RMSSDSamples != 1 || hrv[0].RMSSDAvg == nil || *hrv[0].RMSSDAvg != 41 {
		t.Fatalf("hrv = %+v", hrv)
	}
	resp, err := c.RespiratoryRate(context.Background(), time.Now().Format("2006-01-02"), time.Now().Format("2006-01-02"))
	if err != nil {
		t.Fatal(err)
	}
	if len(resp) != 1 || resp[0].Samples != 1 || resp[0].Min == nil || *resp[0].Min != 14 {
		t.Fatalf("respiratory = %+v", resp)
	}
	charge, err := c.BodyCharge(context.Background(), time.Now().Format("2006-01-02"), time.Now().Format("2006-01-02"))
	if err != nil {
		t.Fatal(err)
	}
	if len(charge) != 0 {
		t.Fatalf("charge = %+v", charge)
	}
}

func writeTestJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
