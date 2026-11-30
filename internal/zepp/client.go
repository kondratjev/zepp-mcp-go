package zepp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	weightAPI   = "https://api-mifit.zepp.com"
	userAgent   = "zepp-mcp-go"
	maxHRDays   = 7
	maxWorkouts = 100
)

var Regions = map[string]string{
	"global": "https://api-mifit.huami.com",
	"eu":     "https://api-mifit-de2.zepp.com",
	"us":     "https://api-mifit-us2.zepp.com",
}

var sportTypes = map[string]string{
	"1":  "run",
	"6":  "walk",
	"8":  "treadmill",
	"9":  "outdoor_cycle",
	"10": "indoor_cycle",
	"49": "strength",
}

type Credentials struct {
	AppToken  string
	Region    string
	APIBase   string
	WeightAPI string
	UserID    string
	Timezone  string
}

type Client struct {
	creds Credentials
	http  *http.Client
	loc   *time.Location
}

type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	if e.Status != 0 {
		return fmt.Sprintf("zepp API HTTP %d: %s", e.Status, e.Message)
	}
	return "zepp API: " + e.Message
}

func NewClient(c Credentials) *Client {
	if c.Region == "" {
		c.Region = DefaultRegion
	}
	if c.APIBase == "" {
		c.APIBase = Regions[c.Region]
	}
	if c.WeightAPI == "" {
		c.WeightAPI = os.Getenv("ZEPP_WEIGHT_API")
	}
	if c.WeightAPI == "" {
		c.WeightAPI = weightAPI
	}
	loc := time.Local
	if c.Timezone != "" && c.Timezone != "Local" {
		if l, err := time.LoadLocation(c.Timezone); err == nil {
			loc = l
		}
	}
	return &Client{
		creds: c,
		http:  &http.Client{Timeout: 30 * time.Second},
		loc:   loc,
	}
}

func (c *Client) Profile(ctx context.Context) (Profile, error) {
	today := time.Now().In(c.loc)
	from := today.AddDate(0, 0, -30).Format("2006-01-02")
	payload, err := c.band(ctx, "summary", from, today.Format("2006-01-02"))
	if err != nil {
		return Profile{}, err
	}
	uid := c.creds.UserID
	if uid == "" {
		uid = discoverUserID(payload)
	}
	if uid == "" {
		return Profile{}, errors.New("zepp: could not discover user id; pass user_id or check the apptoken")
	}
	c.creds.UserID = uid
	return Profile{UserID: uid, Region: c.creds.Region, APIBase: c.creds.APIBase, Timezone: c.loc.String()}, nil
}

func (c *Client) Sync(ctx context.Context, days int) (Snapshot, error) {
	if days <= 0 {
		days = DefaultDays
	}
	now := time.Now().In(c.loc)
	to := now.Format("2006-01-02")

	// Zepp returns at most about 30 days per call.
	daysMap := map[string]map[string]any{}
	var chunks []any
	uid := c.creds.UserID
	for end := now; ; {
		start := end.AddDate(0, 0, -29)
		if start.Before(now.AddDate(0, 0, -(days - 1))) {
			start = now.AddDate(0, 0, -(days - 1))
		}
		payload, err := c.band(ctx, "summary", start.Format("2006-01-02"), end.Format("2006-01-02"))
		if err != nil {
			return Snapshot{}, err
		}
		chunks = append(chunks, payload)
		if uid == "" {
			uid = discoverUserID(payload)
		}
		for date, day := range dayMap(payload) {
			daysMap[date] = day
		}
		if !start.After(now.AddDate(0, 0, -(days - 1))) {
			break
		}
		end = start.AddDate(0, 0, -1)
	}
	if uid == "" {
		return Snapshot{}, errors.New("zepp: could not discover user id; pass user_id or check the apptoken")
	}
	c.creds.UserID = uid

	snap := Snapshot{UserID: uid, FetchedAt: time.Now().UTC(), Days: days, Raw: map[string]any{}}
	keys := make([]string, 0, len(daysMap))
	for date := range daysMap {
		keys = append(keys, date)
	}
	sort.Strings(keys)
	for _, date := range keys {
		day := daysMap[date]
		d := Daily{Date: date}
		if stp, ok := day["stp"].(map[string]any); ok {
			d.Steps = int64(number(stp["ttl"]))
			d.DistanceM = number(stp["dis"])
			d.ActiveKcal = number(stp["cal"])
		}
		if slp, ok := day["slp"].(map[string]any); ok {
			d.RestingHR = integer(slp["rhr"])
			wakeCount := integer(slp["wkc"])
			if wakeCount == 0 {
				wakeCount = integer(slp["wake_count"])
			}
			s := Sleep{Date: date, DeepMinutes: integer(slp["dp"]), LightMinutes: integer(slp["lt"]), REMMinutes: integer(slp["rn"]), AwakeMinutes: integer(slp["wk"]), WakeCount: wakeCount, Score: integer(slp["ss"]), RestingHR: d.RestingHR}
			start, end := parseTime(slp["st"]), parseTime(slp["ed"])
			if !start.IsZero() {
				s.StartAt = start.Format(time.RFC3339)
			}
			if !end.IsZero() {
				s.EndAt = end.Format(time.RFC3339)
			}
			if start.IsZero() && end.IsZero() && s.DeepMinutes == 0 {
				s.DurationMinutes = 0
			} else if !start.IsZero() && !end.IsZero() {
				s.DurationMinutes = int(end.Sub(start).Minutes())
			} else {
				s.DurationMinutes = s.DeepMinutes + s.LightMinutes + s.REMMinutes + s.AwakeMinutes
			}
			if s.DurationMinutes > 0 {
				snap.Sleep = append(snap.Sleep, s)
			}
		}
		if d.Steps > 0 || d.DistanceM > 0 || d.ActiveKcal > 0 || d.RestingHR > 0 {
			snap.Dailies = append(snap.Dailies, d)
		}
	}

	hrFrom := now.AddDate(0, 0, -(min(days, maxHRDays) - 1)).Format("2006-01-02")
	if hrPayload, err := c.band(ctx, "detail", hrFrom, to); err == nil {
		snap.HeartRate = parseHeartRate(hrPayload, c.loc)
		snap.Raw["heart_rate"] = hrPayload
	} else {
		snap.Raw["heart_rate_error"] = err.Error()
	}

	if workouts, raw, err := c.workouts(ctx); err == nil {
		snap.Workouts = workouts
		snap.Raw["workouts"] = raw
	} else {
		snap.Raw["workouts_error"] = err.Error()
	}

	if body, raw, err := c.body(ctx); err == nil {
		snap.Body = body
		snap.Raw["body"] = raw
	} else {
		snap.Raw["body_error"] = err.Error()
	}

	if len(chunks) == 1 {
		snap.Raw["band"] = chunks[0]
	} else {
		snap.Raw["band"] = chunks
	}
	return snap, nil
}

func discoverUserID(payload any) string {
	items, ok := payload.([]any)
	if !ok {
		return ""
	}
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		uid := text(m["uid"])
		if uid != "" && uid != "0" {
			return uid
		}
	}
	return ""
}

func (c *Client) band(ctx context.Context, query, from, to string) (any, error) {
	params := url.Values{}
	params.Set("query_type", query)
	params.Set("device_type", "android_phone")
	params.Set("from_date", from)
	params.Set("to_date", to)
	if c.creds.UserID != "" {
		params.Set("userid", c.creds.UserID)
	}
	var out map[string]any
	if err := c.getJSON(ctx, strings.TrimRight(c.creds.APIBase, "/")+"/v1/data/band_data.json?"+params.Encode(), &out); err != nil {
		return nil, err
	}
	return parseBandPayload(out["data"]), nil
}

func (c *Client) workouts(ctx context.Context) ([]Workout, map[string]any, error) {
	var out map[string]any
	u := strings.TrimRight(c.creds.APIBase, "/") + "/v1/sport/run/history.json?limit=" + strconv.Itoa(maxWorkouts)
	if err := c.getJSON(ctx, u, &out); err != nil {
		return nil, nil, err
	}
	data, _ := out["data"].(map[string]any)
	list, _ := data["summary"].([]any)
	items := make([]Workout, 0, len(list))
	for _, raw := range list {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		w := Workout{
			ID:           text(m["trackid"]),
			Type:         sportTypes[text(m["type"])],
			DistanceM:    number(m["dis"]),
			CaloriesKcal: number(m["calorie"]),
			AvgHR:        integer(m["avg_heart_rate"]),
			MaxHR:        integer(m["max_heart_rate"]),
		}
		if w.Type == "" {
			w.Type = text(m["type"])
		}
		start := parseTime(m["start_time"])
		end := parseTime(m["end_time"])
		duration := int(number(m["run_time"]))
		if start.IsZero() && !end.IsZero() {
			start = end.Add(-time.Duration(duration) * time.Second)
		}
		if end.IsZero() && !start.IsZero() && duration > 0 {
			end = start.Add(time.Duration(duration) * time.Second)
		}
		w.StartAt, w.EndAt = start, end
		if duration > 0 {
			w.DurationMin = duration / 60
		} else if !start.IsZero() && !end.IsZero() {
			w.DurationMin = int(end.Sub(start).Minutes())
		}
		items = append(items, w)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].StartAt.After(items[j].StartAt) })
	return items, out, nil
}

func (c *Client) WorkoutDetail(ctx context.Context, trackID string) (map[string]any, error) {
	if strings.TrimSpace(trackID) == "" {
		return nil, errors.New("zepp: track_id is required")
	}
	params := url.Values{}
	params.Set("trackid", trackID)
	params.Set("source", "web")
	var out map[string]any
	u := strings.TrimRight(c.creds.APIBase, "/") + "/v1/sport/run/detail.json?" + params.Encode()
	if err := c.getJSON(ctx, u, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) body(ctx context.Context) ([]Body, map[string]any, error) {
	if c.creds.UserID == "" {
		return nil, nil, errors.New("zepp: user id is required for body measurements")
	}
	u := c.creds.WeightAPI + "/users/" + url.PathEscape(c.creds.UserID) + "/members/-1/weightRecords?limit=200"
	var out map[string]any
	if err := c.getJSON(ctx, u, &out); err != nil {
		return nil, nil, err
	}
	list, _ := out["items"].([]any)
	items := make([]Body, 0, len(list))
	for _, raw := range list {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		ts := parseTime(m["generatedTime"])
		if ts.IsZero() {
			continue
		}
		summary, _ := m["summary"].(map[string]any)
		b := Body{
			Timestamp:    ts,
			Date:         ts.In(c.loc).Format("2006-01-02"),
			WeightKg:     number(summary["weight"]),
			BMI:          number(summary["bmi"]),
			BodyFatPct:   number(summary["fatRate"]),
			MusclePct:    number(summary["muscleRate"]),
			WaterPct:     number(summary["bodyWaterRate"]),
			BoneMassKg:   number(summary["boneMass"]),
			VisceralFat:  integer(summary["visceralFat"]),
			BMR:          integer(summary["metabolism"]),
			MetabolicAge: integer(summary["muscleAge"]),
		}
		if b.WeightKg > 0 {
			items = append(items, b)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Timestamp.After(items[j].Timestamp) })
	return items, out, nil
}

func (c *Client) getJSON(ctx context.Context, rawURL string, out any) error {
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * 500 * time.Millisecond):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return fmt.Errorf("zepp: build request")
		}
		req.Header.Set("apptoken", c.creds.AppToken)
		req.Header.Set("appPlatform", "web")
		req.Header.Set("appname", "com.xiaomi.hm.health")
		req.Header.Set("User-Agent", userAgent)
		resp, err := c.http.Do(req)
		if err != nil {
			last = sanitizeError(err)
			continue
		}
		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			last = errors.New("zepp: read response")
			continue
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return &APIError{Status: resp.StatusCode, Message: "apptoken rejected or expired"}
		}
		if resp.StatusCode >= 500 {
			last = &APIError{Status: resp.StatusCode, Message: "server error"}
			continue
		}
		if err := json.Unmarshal(body, out); err != nil {
			return &APIError{Status: resp.StatusCode, Message: "invalid JSON response"}
		}
		return nil
	}
	return last
}

func sanitizeError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return fmt.Errorf("zepp request failed: %v", ue.Err)
	}
	return errors.New("zepp request failed")
}

func parseHeartRate(payload any, loc *time.Location) []HeartRate {
	items, ok := payload.([]any)
	if !ok {
		return nil
	}
	var out []HeartRate
	for _, raw := range items {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		date := text(m["date_time"])
		if len(date) > 10 {
			date = date[:10]
		}
		encoded := text(m["data_hr"])
		if encoded == "" || date == "" {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			continue
		}
		start := dayStart(date, loc)
		if start.IsZero() {
			continue
		}
		for minute, bpm := range b {
			if bpm == 0 || bpm == 254 || bpm == 255 || bpm < 30 || bpm > 240 {
				continue
			}
			ts := start.Add(time.Duration(minute) * time.Minute)
			out = append(out, HeartRate{Timestamp: ts.UTC(), Date: date, Minute: minute, BPM: int(bpm), SampleType: "passive"})
		}
	}
	return out
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
