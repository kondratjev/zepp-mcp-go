package zepp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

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
