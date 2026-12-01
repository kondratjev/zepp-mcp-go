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
	return c.syncFrom(ctx, days, time.Time{})
}

func (c *Client) SyncFrom(ctx context.Context, days int, from time.Time) (Snapshot, error) {
	return c.syncFrom(ctx, days, from)
}

func (c *Client) syncFrom(ctx context.Context, days int, from time.Time) (Snapshot, error) {
	if days <= 0 {
		days = DefaultDays
	}
	now := time.Now().In(c.loc)
	to := now.Format("2006-01-02")
	windowStart := now.AddDate(0, 0, -(days - 1))
	if !from.IsZero() {
		from = from.In(c.loc)
		if from.After(now) {
			from = now
		}
		if from.After(windowStart) {
			windowStart = from
		}
	}

	// Zepp returns at most about 30 days per call.
	daysMap := map[string]map[string]any{}
	var chunks []any
	uid := c.creds.UserID
	for end := now; ; {
		start := end.AddDate(0, 0, -29)
		if start.Before(windowStart) {
			start = windowStart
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
		if !start.After(windowStart) {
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

	hrStart := now.AddDate(0, 0, -(min(days, maxHRDays) - 1))
	if windowStart.After(hrStart) {
		hrStart = windowStart
	}
	hrFrom := hrStart.Format("2006-01-02")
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
		source := text(m["source"])
		if source == "" {
			source = "run.mi.com"
		}
		w := Workout{
			ID:               text(m["trackid"]),
			Source:           source,
			Type:             sportTypes[text(m["type"])],
			DistanceM:        number(m["dis"]),
			CaloriesKcal:     number(m["calorie"]),
			AvgHR:            integer(m["avg_heart_rate"]),
			MaxHR:            integer(m["max_heart_rate"]),
			AvgPaceSecPerKm:  number(m["avg_pace"]),
			AvgCadence:       number(m["avg_cadence"]),
			MaxCadence:       number(m["max_cadence"]),
			TotalSteps:       int64(integer(m["total_step"])),
			AltitudeAscendM:  number(m["altitude_ascend"]),
			AltitudeDescendM: number(m["altitude_descend"]),
			AvgStrideM:       number(m["avg_stride_length"]),
			ForefootPct:      number(m["forefoot_ratio"]),
			AvgPowerW:        number(m["avg_power"]),
			ExerciseLoad:     number(m["exercise_load"]),
			RPE:              number(m["rpe"]),
			VO2Max:           number(m["VO2_max"]),
			SpO2Min:          integer(m["spo2_min"]),
			SpO2Max:          integer(m["spo2_max"]),
		}
		if v := number(m["te"]); v != 0 {
			w.AerobicTrainingEffect = round1(v / 10)
			w.AerobicTrainingEffectBand = trainingEffectBand(w.AerobicTrainingEffect)
		}
		if v := number(m["anaerobic_te"]); v != 0 {
			w.AnaerobicTrainingEffect = round1(v / 10)
			w.AnaerobicTrainingEffectBand = trainingEffectBand(w.AnaerobicTrainingEffect)
		}
		if w.Type == "" {
			w.Type = text(m["type"])
		}
		if w.AvgCadence == 0 {
			w.AvgCadence = number(m["avg_frequency"])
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

func trainingEffectBand(v float64) string {
	switch {
	case v < 1:
		return "no effect"
	case v < 2:
		return "minor"
	case v < 3:
		return "maintaining"
	case v < 4:
		return "improving"
	case v < 5:
		return "highly improving"
	default:
		return "overreaching"
	}
}

func (c *Client) Stress(ctx context.Context, from, to string) ([]Stress, error) {
	if err := c.ensureUser(ctx); err != nil {
		return nil, err
	}
	fromMS, toMS, err := c.dayRange(from, to)
	if err != nil {
		return nil, err
	}
	u := strings.TrimRight(c.creds.APIBase, "/") + "/users/" + url.PathEscape(c.creds.UserID) + "/events?" + url.Values{
		"eventType": {"all_day_stress"}, "from": {strconv.FormatInt(fromMS, 10)},
		"to": {strconv.FormatInt(toMS, 10)}, "limit": {"200"},
	}.Encode()
	var out map[string]any
	if err := c.getJSONWithHeaders(ctx, u, &out, deepHeaders(c.loc)); err != nil {
		return nil, err
	}
	var rows []Stress
	for _, m := range responseItems(out) {
		ts := parseTime(m["timestamp"])
		s := Stress{
			Timestamp: ts, Date: ts.In(c.loc).Format("2006-01-02"),
			Avg: integer(m["avgStress"]), Max: integer(m["maxStress"]), Min: integer(m["minStress"]),
			RelaxedPct: integer(m["relaxProportion"]), NormalPct: integer(m["normalProportion"]),
			MediumPct: integer(m["mediumProportion"]), HighPct: integer(m["highProportion"]),
		}
		if raw, ok := m["data"].(string); ok && strings.HasPrefix(strings.TrimSpace(raw), "[") {
			var readings []map[string]any
			if json.Unmarshal([]byte(raw), &readings) == nil {
				for _, r := range readings {
					rt := parseTime(r["time"])
					s.Readings = append(s.Readings, StressReading{Timestamp: rt, Date: rt.In(c.loc).Format("2006-01-02"), Value: integer(r["value"])})
				}
			}
		}
		if !ts.IsZero() {
			rows = append(rows, s)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Timestamp.After(rows[j].Timestamp) })
	return rows, nil
}

func (c *Client) TrainingLoad(ctx context.Context, from, to string) ([]TrainingLoad, error) {
	_, toMS, err := c.dayRange(from, to)
	if err != nil {
		return nil, err
	}
	u := strings.TrimRight(c.creds.APIBase, "/") + "/v2/users/me/events?" + url.Values{
		"eventType": {"exertion"}, "subType": {"algo_result"}, "from": {"0"},
		"to": {strconv.FormatInt(toMS, 10)}, "limit": {"200"},
	}.Encode()
	var out map[string]any
	if err := c.getJSONWithHeaders(ctx, u, &out, deepHeaders(c.loc)); err != nil {
		return nil, err
	}
	var rows []TrainingLoad
	for _, m := range responseItems(out) {
		val, _ := m["value"].(map[string]any)
		plan, _ := val["exercisePlan"].(map[string]any)
		ts := parseTime(m["timestamp"])
		rows = append(rows, TrainingLoad{
			Timestamp: ts, Date: ts.In(c.loc).Format("2006-01-02"),
			ExerciseScore: number(val["exerciseScore"]), TotalScore: number(val["totalScore"]),
			TargetScore: number(val["targetScore"]), CompletionPct: number(val["completionPercent"]),
			RecoveryFactor: number(val["recoveryFactor"]), ATL: number(val["atl"]), CTL: number(val["ctl"]), TSB: number(val["tsb"]),
			HRLower: integer(plan["heartRateLower"]), HRUpper: integer(plan["heartRateUpper"]),
			PlanMinutes: integer(plan["duration"]), Intensity: text(plan["intensity"]),
		})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Timestamp.After(rows[j].Timestamp) })
	return rows, nil
}

func (c *Client) SportLoad(ctx context.Context, from, to string) ([]SportLoad, error) {
	if err := c.ensureUser(ctx); err != nil {
		return nil, err
	}
	u := strings.TrimRight(c.creds.APIBase, "/") + "/v2/watch/users/" + url.PathEscape(c.creds.UserID) + "/WatchSportStatistics/SPORT_LOAD?" + url.Values{
		"startDay": {from}, "endDay": {to}, "limit": {"900"}, "isReverse": {"true"},
	}.Encode()
	var out map[string]any
	if err := c.getJSONWithHeaders(ctx, u, &out, deepHeaders(c.loc)); err != nil {
		return nil, err
	}
	var rows []SportLoad
	for _, m := range responseItems(out) {
		rows = append(rows, SportLoad{
			Date: text(m["dayId"]), DailyLoad: number(m["currnetDayTrainLoad"]), WeeklyLoad: number(m["wtlSum"]),
			OptimalMin: number(m["wtlSumOptimalMin"]), OptimalMax: number(m["wtlSumOptimalMax"]),
			Overreaching: number(m["wtlSumOverreaching"]) != 0,
		})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Date > rows[j].Date })
	return rows, nil
}

func (c *Client) VO2Max(ctx context.Context, from, to string) ([]map[string]any, error) {
	if err := c.ensureUser(ctx); err != nil {
		return nil, err
	}
	u := strings.TrimRight(c.creds.APIBase, "/") + "/v2/watch/users/" + url.PathEscape(c.creds.UserID) + "/WatchSportStatistics/VO2_MAX?" + url.Values{
		"startDay": {from}, "endDay": {to}, "limit": {"900"}, "isReverse": {"true"},
	}.Encode()
	var out map[string]any
	if err := c.getJSONWithHeaders(ctx, u, &out, deepHeaders(c.loc)); err != nil {
		return nil, err
	}
	return responseItems(out), nil
}

func (c *Client) HealthEvents(ctx context.Context, eventType, subType, from, to, version string, limit int) ([]map[string]any, error) {
	if err := c.ensureUser(ctx); err != nil {
		return nil, err
	}
	fromMS, toMS, err := c.dayRange(from, to)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	params := url.Values{
		"eventType": {eventType}, "from": {strconv.FormatInt(fromMS, 10)},
		"to": {strconv.FormatInt(toMS, 10)}, "limit": {strconv.Itoa(limit)}, "reverse": {"1"},
	}
	if subType != "" {
		params.Set("subType", subType)
	}
	base := strings.TrimRight(c.creds.APIBase, "/")
	if version == "v2" {
		base += "/v2/users/me/events"
	} else {
		params.Set("userId", c.creds.UserID)
		base += "/users/" + url.PathEscape(c.creds.UserID) + "/events"
	}
	var out map[string]any
	if err := c.getJSONWithHeaders(ctx, base+"?"+params.Encode(), &out, deepHeaders(c.loc)); err != nil {
		return nil, err
	}
	rows := responseItems(out)
	sort.Slice(rows, func(i, j int) bool { return parseTime(rows[i]["timestamp"]).After(parseTime(rows[j]["timestamp"])) })
	return rows, nil
}

func (c *Client) SpO2(ctx context.Context, from, to string) ([]SpO2, error) {
	items, err := c.HealthEvents(ctx, "blood_oxygen", "", from, to, "v1", 1000)
	if err != nil {
		return nil, err
	}
	rows := make([]SpO2, 0, len(items))
	for _, m := range items {
		ts := parseTime(m["timestamp"])
		s := SpO2{
			Timestamp: ts, Date: ts.In(c.loc).Format("2006-01-02"), SubType: text(m["subType"]),
			ODI: number(m["odi"]), ODICount: integer(m["odiNum"]), Score: integer(m["score"]),
		}
		extra := extraMap(m["extra"])
		if s.Spo2Pct = integer(extra["spo2"]); s.Spo2Pct == 0 {
			s.Spo2Pct = integer(m["spo2"])
		}
		s.DecreasePct = number(extra["spo2_decrease"])
		if !ts.IsZero() {
			rows = append(rows, s)
		}
	}
	return rows, nil
}

func (c *Client) PAI(ctx context.Context, from, to string) ([]PAI, error) {
	items, err := c.HealthEvents(ctx, "PaiHealthInfo", "", from, to, "v1", 1000)
	if err != nil {
		return nil, err
	}
	rows := make([]PAI, 0, len(items))
	for _, m := range items {
		ts := parseTime(m["timestamp"])
		activities := 0
		if raw := text(m["activityScores"]); raw != "" {
			var scores []any
			if json.Unmarshal([]byte(raw), &scores) == nil {
				activities = len(scores)
			}
		}
		rows = append(rows, PAI{
			Timestamp: ts, Date: firstNonEmpty(text(m["date"]), ts.In(c.loc).Format("2006-01-02")),
			DailyPAI: number(m["dailyPai"]), TotalPAI: number(m["totalPai"]),
			LowPAI: number(m["lowZonePai"]), MediumPAI: number(m["mediumZonePai"]), HighPAI: number(m["highZonePai"]),
			LowMinutes: integer(m["lowZoneMinutes"]), MedMinutes: integer(m["mediumZoneMinutes"]), HighMinutes: integer(m["highZoneMinutes"]),
			MaxHR: integer(m["maxHr"]), RestHR: integer(m["restHr"]), Activities: activities,
		})
	}
	return rows, nil
}

func (c *Client) SkinTemperature(ctx context.Context, from, to string) ([]SkinTemperature, error) {
	items, err := c.HealthEvents(ctx, "readiness", "watch_score", from, to, "v2", 500)
	if err != nil {
		return nil, err
	}
	rows := make([]SkinTemperature, 0, len(items))
	for _, m := range items {
		ts := parseTime(m["timestamp"])
		val, _ := m["value"].(map[string]any)
		s := SkinTemperature{Timestamp: ts, Date: ts.In(c.loc).Format("2006-01-02"), DeviceID: text(val["deviceId"])}
		if v, ok := sentinel(val["skinTempCalibrated"]); ok {
			f := float64(v) / 100
			s.DeltaC = &f
		}
		if v, ok := sentinel(val["skinTempScore"]); ok {
			s.Score = &v
		}
		if v, ok := sentinel(val["skinTempBaseLine"]); ok {
			s.Baseline = &v
		}
		if !ts.IsZero() {
			rows = append(rows, s)
		}
	}
	return rows, nil
}

func extraMap(v any) map[string]any {
	switch x := v.(type) {
	case map[string]any:
		return x
	case string:
		var m map[string]any
		if json.Unmarshal([]byte(x), &m) == nil {
			return m
		}
	}
	return map[string]any{}
}

func sentinel(v any) (int, bool) {
	n := integer(v)
	if n == 255 || n == -10 {
		return 0, false
	}
	return n, v != nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (c *Client) ensureUser(ctx context.Context) error {
	if c.creds.UserID != "" {
		return nil
	}
	_, err := c.Profile(ctx)
	return err
}

func (c *Client) dayRange(from, to string) (int64, int64, error) {
	start, err := time.ParseInLocation("2006-01-02", from, c.loc)
	if err != nil {
		return 0, 0, fmt.Errorf("zepp: invalid from date %q", from)
	}
	end, err := time.ParseInLocation("2006-01-02", to, c.loc)
	if err != nil {
		return 0, 0, fmt.Errorf("zepp: invalid to date %q", to)
	}
	return start.UnixMilli(), end.Add(24*time.Hour).UnixMilli() - 1, nil
}

func deepHeaders(loc *time.Location) map[string]string {
	return map[string]string{
		"appplatform": "ios_phone", "appname": "com.huami.midong", "v": "2.0",
		"timezone": loc.String(), "accept": "*/*",
	}
}

func responseItems(out map[string]any) []map[string]any {
	v, _ := out["items"].([]any)
	if len(v) == 0 {
		v, _ = out["data"].([]any)
	}
	rows := make([]map[string]any, 0, len(v))
	for _, raw := range v {
		if m, ok := raw.(map[string]any); ok {
			rows = append(rows, m)
		}
	}
	return rows
}

func (c *Client) WorkoutDetail(ctx context.Context, trackID, source string) (map[string]any, error) {
	if strings.TrimSpace(trackID) == "" {
		return nil, errors.New("zepp: track_id is required")
	}
	if source == "" {
		source = "run.mi.com"
	}
	params := url.Values{}
	params.Set("trackid", trackID)
	params.Set("source", source)
	if c.creds.UserID != "" {
		params.Set("userid", c.creds.UserID)
	}
	var out map[string]any
	u := strings.TrimRight(c.creds.APIBase, "/") + "/v1/sport/run/detail.json?" + params.Encode()
	if err := c.getJSON(ctx, u, &out); err != nil {
		return nil, err
	}
	if message := text(out["error"]); message != "" {
		return nil, &APIError{Status: integer(out["status"]), Message: message}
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
	return c.getJSONWithHeaders(ctx, rawURL, out, nil)
}

func (c *Client) getJSONWithHeaders(ctx context.Context, rawURL string, out any, headers map[string]string) error {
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
		if headers == nil {
			req.Header.Set("appPlatform", "web")
			req.Header.Set("appname", "com.xiaomi.hm.health")
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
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
