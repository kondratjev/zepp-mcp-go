package zepp

import (
	"context"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const maxWorkouts = 100

var sportTypes = map[string]string{
	"1":  "run",
	"6":  "walk",
	"8":  "treadmill",
	"9":  "outdoor_cycle",
	"10": "indoor_cycle",
	"49": "strength",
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
