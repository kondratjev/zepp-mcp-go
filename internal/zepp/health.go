package zepp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Readiness is one morning recovery score and its verified components.
type Readiness struct {
	Date                 string    `json:"date"`
	ComputedAt           time.Time `json:"computed_at,omitempty"`
	Score                *int      `json:"readiness_score,omitempty"`
	HRVScore             *int      `json:"hrv_score,omitempty"`
	RestingHRScore       *int      `json:"resting_hr_score,omitempty"`
	SkinTemperatureScore *int      `json:"skin_temperature_score,omitempty"`
	SleepBreathingScore  *int      `json:"sleep_breathing_score,omitempty"`
	PhysicalScore        *int      `json:"physical_score,omitempty"`
	MentalScore          *int      `json:"mental_score,omitempty"`
	AFibScore            *int      `json:"afib_score,omitempty"`
	SleepHRVRMSSD        *float64  `json:"sleep_hrv_rmssd_ms,omitempty"`
	SleepRestingHR       *int      `json:"sleep_resting_hr_bpm,omitempty"`
	SkinTempOffsetRaw    *float64  `json:"skin_temperature_offset_raw_unverified,omitempty"`
	StatusCode           *int      `json:"status_code,omitempty"`
}

// HRVDay is one local day of heart-rate variability samples.
type HRVDay struct {
	Date             string   `json:"date"`
	RMSSDMin         *float64 `json:"rmssd_min_ms,omitempty"`
	RMSSDMax         *float64 `json:"rmssd_max_ms,omitempty"`
	RMSSDAvg         *float64 `json:"rmssd_avg_ms,omitempty"`
	RMSSDSamples     int      `json:"rmssd_samples"`
	SDNNMin          *float64 `json:"sdnn_min_ms,omitempty"`
	SDNNMax          *float64 `json:"sdnn_max_ms,omitempty"`
	SDNNAvg          *float64 `json:"sdnn_avg_ms,omitempty"`
	SDNNSamples      int      `json:"sdnn_samples"`
	SDNNUnitVerified bool     `json:"sdnn_unit_verified"`
}

// RespiratoryDay is one local day of respiratory-rate readings.
type RespiratoryDay struct {
	Date    string   `json:"date"`
	Min     *int     `json:"min_breaths_per_minute,omitempty"`
	Max     *int     `json:"max_breaths_per_minute,omitempty"`
	Avg     *float64 `json:"avg_breaths_per_minute,omitempty"`
	Samples int      `json:"samples"`
}

// BodyChargeDay is one local day of Body Charge scores.
type BodyChargeDay struct {
	Date        string   `json:"date"`
	Min         *int     `json:"min,omitempty"`
	Max         *int     `json:"max,omitempty"`
	Avg         *float64 `json:"avg,omitempty"`
	Samples     int      `json:"samples"`
	MentalAvg   *float64 `json:"mental_avg_unverified,omitempty"`
	PhysicalAvg *float64 `json:"physical_avg_unverified,omitempty"`
}

// SleepBreathing is one night of overnight oxygen desaturation data.
type SleepBreathing struct {
	Date               string   `json:"date"`
	ODI                *float64 `json:"odi_events_per_hour,omitempty"`
	DesaturationEvents *int     `json:"desaturation_events,omitempty"`
	MeasuredMinutes    *int     `json:"measured_minutes,omitempty"`
	Score              *int     `json:"sleep_breathing_score,omitempty"`
	Valid              *int     `json:"validity_code,omitempty"`
}

// DailyHealth is one day of activity totals against Zepp goals.
type DailyHealth struct {
	Date                 string  `json:"date"`
	Steps                int64   `json:"steps"`
	StepGoal             int64   `json:"step_goal,omitempty"`
	StepGoalMet          bool    `json:"step_goal_met"`
	ActiveKcal           float64 `json:"active_calories_kcal"`
	CalorieGoal          float64 `json:"calorie_goal_kcal,omitempty"`
	CalorieGoalMet       bool    `json:"calorie_goal_met"`
	ActiveMinutes        int     `json:"active_minutes"`
	ActiveMinutesGoal    int     `json:"active_minutes_goal,omitempty"`
	ActiveMinutesGoalMet bool    `json:"active_minutes_goal_met"`
	OnFootDistanceM      float64 `json:"on_foot_workout_distance_m,omitempty"`
	CyclingDistanceM     float64 `json:"cycling_workout_distance_m,omitempty"`
}

func (c *Client) Readiness(ctx context.Context, from, to string) ([]Readiness, error) {
	items, err := c.eventItemsV2(ctx, "readiness", "watch_score", from, to, 20)
	if err != nil {
		return nil, err
	}
	rows := make([]Readiness, 0, len(items))
	for _, m := range items {
		val := objectValue(m["value"])
		itemTime := parseTime(m["timestamp"])
		dayTime := parseTime(val["timestamp"])
		if dayTime.IsZero() {
			dayTime = itemTime
		}
		if dayTime.IsZero() {
			continue
		}
		loc := eventZone(val["timezoneId"], c.loc)
		r := Readiness{
			Date:                 dayTime.In(loc).Format("2006-01-02"),
			ComputedAt:           itemTime,
			Score:                metricInt(val["rdnsScore"]),
			HRVScore:             metricInt(val["hrvScore"]),
			RestingHRScore:       metricInt(val["rhrScore"]),
			SkinTemperatureScore: metricInt(val["skinTempScore"]),
			SleepBreathingScore:  metricInt(val["ahiScore"]),
			PhysicalScore:        metricInt(val["phyScore"]),
			MentalScore:          metricInt(val["mentScore"]),
			AFibScore:            metricInt(val["afibScore"]),
			StatusCode:           metricInt(val["status"]),
		}
		if v := number(val["sleepHRV"]); v > 0 {
			r.SleepHRVRMSSD = &v
		}
		if v := integer(val["sleepRHR"]); v > 0 && v != 255 {
			r.SleepRestingHR = &v
		}
		if v, ok := rawMetric(val["skinTempCalibrated"]); ok {
			r.SkinTempOffsetRaw = &v
		}
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Date > rows[j].Date })
	return rows, nil
}

func (c *Client) HRV(ctx context.Context, from, to string) ([]HRVDay, error) {
	rmssdItems, rmssdErr := c.eventItemsV2(ctx, "HRVRMSSD", "real_data", from, to, 20)
	sdnnItems, sdnnErr := c.eventItemsV2(ctx, "hrv_sdnn", "real_data", from, to, 20)
	if rmssdErr != nil && sdnnErr != nil {
		return nil, rmssdErr
	}
	rmssd := collectTimedSamples(rmssdItems, "hrv", c.loc)
	sdnn := collectTimedSamples(sdnnItems, "sdnn", c.loc)
	type acc struct{ rmssd, sdnn []float64 }
	byDate := map[string]*acc{}
	for date, values := range rmssd {
		if byDate[date] == nil {
			byDate[date] = &acc{}
		}
		byDate[date].rmssd = values
	}
	for date, values := range sdnn {
		if byDate[date] == nil {
			byDate[date] = &acc{}
		}
		byDate[date].sdnn = values
	}
	rows := make([]HRVDay, 0, len(byDate))
	for date, values := range byDate {
		row := HRVDay{Date: date, RMSSDSamples: len(values.rmssd), SDNNSamples: len(values.sdnn), SDNNUnitVerified: false}
		row.RMSSDMin, row.RMSSDMax, row.RMSSDAvg = floatStats(values.rmssd)
		row.SDNNMin, row.SDNNMax, row.SDNNAvg = floatStats(values.sdnn)
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Date > rows[j].Date })
	return rows, nil
}

func (c *Client) RespiratoryRate(ctx context.Context, from, to string) ([]RespiratoryDay, error) {
	items, err := c.eventItemsV2(ctx, "RespiratoryRate", "real_data", from, to, 20)
	if err != nil {
		return nil, err
	}
	type acc struct{ values []float64 }
	byDate := map[string]*acc{}
	for _, m := range items {
		val := objectValue(m["value"])
		base := parseTime(m["timestamp"])
		encoded := text(val["measurements"])
		if base.IsZero() || encoded == "" {
			continue
		}
		minutes, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			continue
		}
		loc := c.loc
		if periods, ok := val["timeZone"].([]any); ok && len(periods) > 0 {
			if period, ok := periods[0].(map[string]any); ok {
				if offset := number(period["offset"]); offset != 0 {
					loc = time.FixedZone("", int(offset))
				}
			}
		}
		for index, reading := range minutes {
			if reading == 0 || reading >= 255 {
				continue
			}
			date := base.Add(time.Duration(index) * time.Minute).In(loc).Format("2006-01-02")
			if byDate[date] == nil {
				byDate[date] = &acc{}
			}
			byDate[date].values = append(byDate[date].values, float64(reading))
		}
	}
	rows := make([]RespiratoryDay, 0, len(byDate))
	for date, values := range byDate {
		row := RespiratoryDay{Date: date, Samples: len(values.values)}
		row.Min, row.Max, row.Avg = intStats(values.values)
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Date > rows[j].Date })
	return rows, nil
}

func (c *Client) BodyCharge(ctx context.Context, from, to string) ([]BodyChargeDay, error) {
	items, err := c.eventItemsV2(ctx, "Charge", "real_data", from, to, 20)
	if err != nil {
		return nil, err
	}
	type acc struct {
		values           []float64
		mental, physical []float64
	}
	byDate := map[string]*acc{}
	for _, m := range items {
		val := objectValue(m["value"])
		start := parseTime(val["startTime"])
		samples, ok := val["samples"].([]any)
		if start.IsZero() || !ok {
			continue
		}
		for _, raw := range samples {
			sample, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			total := integer(sample["total"])
			offset := number(sample["s"])
			if total < 0 || total == 255 || offset == 0 && sample["s"] == nil {
				continue
			}
			date := start.Add(time.Duration(offset) * time.Millisecond).In(c.loc).Format("2006-01-02")
			if byDate[date] == nil {
				byDate[date] = &acc{}
			}
			byDate[date].values = append(byDate[date].values, float64(total))
			if v := integer(sample["mental"]); v >= 0 && v != 255 {
				byDate[date].mental = append(byDate[date].mental, float64(v))
			}
			if v := integer(sample["physical"]); v >= 0 && v != 255 {
				byDate[date].physical = append(byDate[date].physical, float64(v))
			}
		}
	}
	rows := make([]BodyChargeDay, 0, len(byDate))
	for date, values := range byDate {
		row := BodyChargeDay{Date: date, Samples: len(values.values)}
		row.Min, row.Max, row.Avg = intStats(values.values)
		if len(values.mental) > 0 {
			v := round1(mean(values.mental))
			row.MentalAvg = &v
		}
		if len(values.physical) > 0 {
			v := round1(mean(values.physical))
			row.PhysicalAvg = &v
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Date > rows[j].Date })
	return rows, nil
}

func (c *Client) SleepBreathing(ctx context.Context, from, to string) ([]SleepBreathing, error) {
	if err := c.ensureUser(ctx); err != nil {
		return nil, err
	}
	start, err := time.ParseInLocation("2006-01-02", from, c.loc)
	if err != nil {
		return nil, fmt.Errorf("zepp: invalid from date %q", from)
	}
	end, err := time.ParseInLocation("2006-01-02", to, c.loc)
	if err != nil {
		return nil, fmt.Errorf("zepp: invalid to date %q", to)
	}
	type acc struct {
		row SleepBreathing
		at  time.Time
	}
	byKey := map[string]acc{}
	for day := start; !day.After(end); {
		chunkEnd := day.AddDate(0, 0, 30)
		if chunkEnd.After(end) {
			chunkEnd = end
		}
		query := url.Values{
			"eventType": {"blood_oxygen"}, "subType": {"odi"},
			"from": {day.Format("2006-01-02")}, "to": {chunkEnd.Format("2006-01-02")},
			"timeZone": {c.loc.String()}, "limit": {"31"},
		}
		u := strings.TrimRight(c.creds.APIBase, "/") + "/users/" + url.PathEscape(c.creds.UserID) + "/events/dateString?" + query.Encode()
		var payload map[string]any
		if err := c.getJSONWithHeaders(ctx, u, &payload, deepHeaders(c.loc)); err != nil {
			return nil, err
		}
		for _, m := range responseItems(payload) {
			ts := parseTime(m["timestamp"])
			if ts.IsZero() {
				continue
			}
			row := SleepBreathing{Date: ts.In(c.loc).Format("2006-01-02")}
			if v, ok := rawMetric(m["odi"]); ok && v >= 0 {
				row.ODI = &v
			}
			if v := integer(m["odiNum"]); v >= 0 && m["odiNum"] != nil {
				row.DesaturationEvents = &v
			}
			if seconds := number(m["cost"]); seconds > 0 {
				v := int(seconds/60 + 0.5)
				row.MeasuredMinutes = &v
			}
			if v := integer(m["score"]); v >= 0 && v <= 100 && m["score"] != nil {
				row.Score = &v
			}
			if v := integer(m["valid"]); m["valid"] != nil {
				row.Valid = &v
			}
			key := row.Date + "|" + ts.UTC().Format(time.RFC3339Nano)
			if _, ok := byKey[key]; !ok {
				byKey[key] = acc{row: row, at: ts}
			}
		}
		day = chunkEnd.AddDate(0, 0, 1)
	}
	rows := make([]SleepBreathing, 0, len(byKey))
	for _, v := range byKey {
		rows = append(rows, v.row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Date > rows[j].Date })
	return rows, nil
}

func (c *Client) DailyHealth(ctx context.Context, from, to string) ([]DailyHealth, error) {
	items, err := c.eventItemsV2(ctx, "DailyHealth", "summary", from, to, 20)
	if err != nil {
		return nil, err
	}
	rows := make([]DailyHealth, 0, len(items))
	for _, m := range items {
		val := objectValue(m["value"])
		samples, _ := val["samples"].([]any)
		for _, raw := range samples {
			sample, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			date := text(sample["dateString"])
			if date == "" {
				continue
			}
			row := DailyHealth{
				Date:              date,
				Steps:             int64(integer(sample["totalSteps"])),
				StepGoal:          int64(integer(sample["stepGoal"])),
				ActiveKcal:        number(sample["totalCalories"]),
				CalorieGoal:       number(sample["calorieGoal"]),
				ActiveMinutes:     integer(sample["totalBurningDuration"]),
				ActiveMinutesGoal: integer(sample["burningDurationGoal"]),
				OnFootDistanceM:   number(sample["totalRunningDistance"]),
				CyclingDistanceM:  number(sample["totalCyclingDistance"]),
			}
			row.StepGoalMet = row.StepGoal > 0 && row.Steps >= row.StepGoal
			row.CalorieGoalMet = row.CalorieGoal > 0 && row.ActiveKcal >= row.CalorieGoal
			row.ActiveMinutesGoalMet = row.ActiveMinutesGoal > 0 && row.ActiveMinutes >= row.ActiveMinutesGoal
			rows = append(rows, row)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Date > rows[j].Date })
	return rows, nil
}

func (c *Client) eventItemsV2(ctx context.Context, eventType, subType, from, to string, limit int) ([]map[string]any, error) {
	if err := c.ensureUser(ctx); err != nil {
		return nil, err
	}
	fromMS, toMS, err := c.dayRange(from, to)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	seen := map[string]bool{}
	rows := make([]map[string]any, 0, limit)
	cursor := fromMS
	for page := 0; page < 50; page++ {
		params := url.Values{
			"eventType": {eventType}, "from": {strconv.FormatInt(cursor, 10)},
			"to": {strconv.FormatInt(toMS, 10)}, "limit": {strconv.Itoa(limit)},
		}
		if subType != "" {
			params.Set("subType", subType)
		}
		u := strings.TrimRight(c.creds.APIBase, "/") + "/v2/users/me/events?" + params.Encode()
		var payload map[string]any
		if err := c.getJSONWithHeaders(ctx, u, &payload, deepHeaders(c.loc)); err != nil {
			return nil, err
		}
		items := responseItems(payload)
		if len(items) == 0 {
			break
		}
		var last int64
		for _, item := range items {
			encoded, _ := json.Marshal(item)
			key := string(encoded)
			if !seen[key] {
				seen[key] = true
				rows = append(rows, item)
			}
			if ts := parseTime(item["timestamp"]); !ts.IsZero() {
				if ms := ts.UnixMilli(); ms > last {
					last = ms
				}
			}
		}
		if len(items) < limit || last == 0 {
			break
		}
		if last > cursor {
			cursor = last
		} else {
			cursor = last + 1
		}
	}
	return rows, nil
}

func collectTimedSamples(items []map[string]any, field string, fallback *time.Location) map[string][]float64 {
	out := map[string][]float64{}
	for _, m := range items {
		val := objectValue(m["value"])
		start := parseTime(val["startTime"])
		samples, _ := val["samples"].([]any)
		if start.IsZero() {
			continue
		}
		loc := eventZone(val["timeZone"], fallback)
		for _, raw := range samples {
			sample, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			offset := number(sample["s"])
			reading := number(sample[field])
			if reading <= 0 {
				continue
			}
			date := start.Add(time.Duration(offset) * time.Millisecond).In(loc).Format("2006-01-02")
			out[date] = append(out[date], reading)
		}
	}
	return out
}

func objectValue(v any) map[string]any {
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

func eventZone(v any, fallback *time.Location) *time.Location {
	name := text(v)
	if i := strings.LastIndex(name, ","); i >= 0 {
		name = name[i+1:]
	}
	if loc, err := time.LoadLocation(strings.TrimSpace(name)); err == nil {
		return loc
	}
	return fallback
}

func metricInt(v any) *int {
	n := integer(v)
	if v == nil || n < 0 || n == 255 || n == 32767 {
		return nil
	}
	return &n
}

func rawMetric(v any) (float64, bool) {
	n := number(v)
	if v == nil || n == 255 || n == 32767 {
		return 0, false
	}
	return n, true
}

func floatStats(values []float64) (min, max, avg *float64) {
	if len(values) == 0 {
		return nil, nil, nil
	}
	lo, hi := values[0], values[0]
	sum := 0.0
	for _, v := range values {
		if v < lo {
			lo = v
		}
		if v > hi {
			hi = v
		}
		sum += v
	}
	a := round1(sum / float64(len(values)))
	return &lo, &hi, &a
}

func intStats(values []float64) (min, max *int, avg *float64) {
	if len(values) == 0 {
		return nil, nil, nil
	}
	lo, hi := values[0], values[0]
	sum := 0.0
	for _, v := range values {
		if v < lo {
			lo = v
		}
		if v > hi {
			hi = v
		}
		sum += v
	}
	l, h := int(lo), int(hi)
	a := round1(sum / float64(len(values)))
	return &l, &h, &a
}

func mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}
