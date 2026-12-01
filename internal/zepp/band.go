package zepp

import (
	"context"
	"encoding/base64"
	"errors"
	"net/url"
	"sort"
	"strings"
	"time"
)

const maxHRDays = 7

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
