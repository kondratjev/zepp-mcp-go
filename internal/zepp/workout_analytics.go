package zepp

import (
	"errors"
	"math"
	"sort"
	"time"
)

type WorkoutSplit struct {
	Index          int     `json:"index"`
	StartM         float64 `json:"start_m"`
	EndM           float64 `json:"end_m"`
	DurationSec    float64 `json:"duration_sec"`
	PaceSecPerKm   float64 `json:"pace_sec_per_km"`
	AvgHR          int     `json:"avg_heart_rate_bpm,omitempty"`
	MaxHR          int     `json:"max_heart_rate_bpm,omitempty"`
	ElevationGainM float64 `json:"elevation_gain_m,omitempty"`
}

type HRZone struct {
	Zone    int     `json:"zone"`
	Name    string  `json:"name"`
	MinBPM  int     `json:"min_bpm"`
	MaxBPM  int     `json:"max_bpm,omitempty"`
	Seconds float64 `json:"seconds"`
	Percent float64 `json:"percent"`
}

type WorkoutAnalytics struct {
	TrackID        string         `json:"track_id"`
	Source         string         `json:"source,omitempty"`
	Sport          string         `json:"sport,omitempty"`
	StartAt        time.Time      `json:"start_at,omitempty"`
	DurationSec    float64        `json:"duration_sec"`
	DistanceM      float64        `json:"distance_m"`
	AvgHR          int            `json:"avg_heart_rate_bpm,omitempty"`
	MaxHR          int            `json:"max_heart_rate_bpm,omitempty"`
	CaloriesKcal   float64        `json:"calories_kcal,omitempty"`
	SplitMeters    float64        `json:"split_meters"`
	Splits         []WorkoutSplit `json:"splits"`
	HRZoneBasis    string         `json:"hr_zone_basis"`
	MaxHRUsed      int            `json:"max_hr_used"`
	Zones          []HRZone       `json:"hr_zones"`
	ElevationGainM float64        `json:"elevation_gain_m,omitempty"`
}

type hrSample struct {
	Second int
	BPM    int
}

func ParseWorkoutAnalytics(detail map[string]any, workout Workout, splitMeters float64) (WorkoutAnalytics, error) {
	data, _ := detail["data"].(map[string]any)
	if data == nil {
		data = detail
	}
	if splitMeters <= 0 {
		splitMeters = 1000
	}
	times := cumulative(parseSingle(data["time"]))
	distances := monotonic(parseSingle(data["distance"]))
	if len(distances) == 0 {
		distances = monotonic(parseSingle(data["dis"]))
	}
	hr := sortedHR(parsePairs(data["heart_rate"]))
	alt := parseSingle(data["altitude"])

	out := WorkoutAnalytics{
		TrackID:      workout.ID,
		Source:       workout.Source,
		Sport:        workout.Type,
		StartAt:      workout.StartAt,
		AvgHR:        workout.AvgHR,
		MaxHR:        workout.MaxHR,
		CaloriesKcal: workout.CaloriesKcal,
		SplitMeters:  splitMeters,
		Zones:        []HRZone{},
		Splits:       []WorkoutSplit{},
	}
	if out.TrackID == "" {
		out.TrackID = firstText(detail["trackid"], detail["track_id"])
	}
	if len(times) == 0 && len(distances) == 0 && len(hr) == 0 {
		return WorkoutAnalytics{}, errors.New("zepp: workout detail has no time, distance or heart-rate series")
	}
	if len(times) > 0 {
		out.DurationSec = times[len(times)-1]
	}
	if out.DurationSec == 0 && workout.DurationMin > 0 {
		out.DurationSec = float64(workout.DurationMin * 60)
	}
	if len(distances) > 0 {
		out.DistanceM = distances[len(distances)-1]
	}
	if out.DistanceM == 0 {
		out.DistanceM = workout.DistanceM
	}
	out.ElevationGainM = elevationGain(alt)
	if len(hr) > 0 {
		if out.AvgHR == 0 {
			out.AvgHR = weightedHR(hr, 0, out.DurationSec)
		}
		if out.MaxHR == 0 {
			for _, s := range hr {
				if s.BPM > out.MaxHR {
					out.MaxHR = s.BPM
				}
			}
		}
	}
	out.Splits = buildSplits(times, distances, hr, alt, splitMeters)
	out.Zones, out.HRZoneBasis, out.MaxHRUsed = buildZones(hr, out.MaxHR, out.DurationSec)
	return out, nil
}

func monotonic(values []float64) []float64 {
	if len(values) < 2 {
		return values
	}
	increasing := true
	for i := 1; i < len(values); i++ {
		if values[i] < values[i-1] {
			increasing = false
			break
		}
	}
	if increasing {
		return values
	}
	return cumulative(values)
}

func sortedHR(values map[int]float64) []hrSample {
	out := make([]hrSample, 0, len(values))
	for sec, bpm := range values {
		v := int(math.Round(bpm))
		if v > 0 && v < 300 {
			out = append(out, hrSample{Second: sec, BPM: v})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Second < out[j].Second })
	return out
}

func buildSplits(times, distances []float64, hr []hrSample, alt []float64, splitMeters float64) []WorkoutSplit {
	if len(distances) == 0 || len(times) == 0 {
		return []WorkoutSplit{}
	}
	count := min(len(times), len(distances))
	if count < 2 {
		return []WorkoutSplit{}
	}
	total := distances[count-1]
	if total <= 0 {
		return []WorkoutSplit{}
	}
	var out []WorkoutSplit
	startT, startD := times[0], distances[0]
	next := startD + splitMeters
	for i := 1; i < count && len(out) < 200; i++ {
		prevT, prevD := times[i-1], distances[i-1]
		t, d := times[i], distances[i]
		for d >= next && next > startD && len(out) < 200 {
			frac := 0.0
			if d > prevD {
				frac = (next - prevD) / (d - prevD)
			}
			crossT := prevT + frac*(t-prevT)
			out = append(out, newSplit(len(out)+1, startT, crossT, startD, next, hr, alt, times, distances))
			startT, startD = crossT, next
			next += splitMeters
		}
	}
	if total > startD+1 {
		out = append(out, newSplit(len(out)+1, startT, times[count-1], startD, total, hr, alt, times, distances))
	}
	return out
}

func newSplit(index int, startT, endT, startD, endD float64, hr []hrSample, alt []float64, times, distances []float64) WorkoutSplit {
	duration := math.Max(0, endT-startT)
	pace := 0.0
	if duration > 0 && endD > startD {
		pace = duration / ((endD - startD) / 1000)
	}
	s := WorkoutSplit{
		Index:          index,
		StartM:         round1(startD),
		EndM:           round1(endD),
		DurationSec:    round1(duration),
		PaceSecPerKm:   round1(pace),
		ElevationGainM: round1(elevationBetween(alt, times, distances, startD, endD)),
	}
	avg, max := hrBetween(hr, startT, endT)
	s.AvgHR, s.MaxHR = avg, max
	return s
}

func hrBetween(hr []hrSample, start, end float64) (int, int) {
	if len(hr) == 0 || end <= start {
		return 0, 0
	}
	var sum float64
	var seconds float64
	maxHR := 0
	for i, sample := range hr {
		next := end
		if i+1 < len(hr) {
			next = float64(hr[i+1].Second)
		}
		from := math.Max(start, float64(sample.Second))
		to := math.Min(end, next)
		if to <= from {
			continue
		}
		sum += float64(sample.BPM) * (to - from)
		seconds += to - from
		if sample.BPM > maxHR {
			maxHR = sample.BPM
		}
	}
	if seconds == 0 {
		return 0, maxHR
	}
	return int(math.Round(sum / seconds)), maxHR
}

func weightedHR(hr []hrSample, start, end float64) int {
	avg, _ := hrBetween(hr, start, end)
	return avg
}

func elevationBetween(alt, times, distances []float64, startD, endD float64) float64 {
	if len(alt) < 2 || len(times) == 0 || len(distances) == 0 {
		return 0
	}
	count := min(len(alt), min(len(times), len(distances)))
	var gain float64
	for i := 1; i < count; i++ {
		if distances[i] < startD || distances[i-1] > endD {
			continue
		}
		a, b := alt[i-1], alt[i]
		if a == -2000000 || b == -2000000 {
			continue
		}
		if b > a {
			gain += (b - a) / 100
		}
	}
	return gain
}

func elevationGain(alt []float64) float64 {
	var gain float64
	for i := 1; i < len(alt); i++ {
		if alt[i-1] == -2000000 || alt[i] == -2000000 {
			continue
		}
		if alt[i] > alt[i-1] {
			gain += (alt[i] - alt[i-1]) / 100
		}
	}
	return round1(gain)
}

func buildZones(hr []hrSample, maxHR int, duration float64) ([]HRZone, string, int) {
	if len(hr) == 0 {
		return []HRZone{}, "", 0
	}
	if maxHR <= 0 || maxHR > 230 {
		maxHR = 0
		for _, sample := range hr {
			if sample.BPM > maxHR {
				maxHR = sample.BPM
			}
		}
	}
	if maxHR < 100 {
		return []HRZone{}, "", maxHR
	}
	bounds := []int{0, 60, 70, 80, 90}
	zones := []HRZone{
		{Zone: 1, Name: "recovery"},
		{Zone: 2, Name: "easy"},
		{Zone: 3, Name: "aerobic"},
		{Zone: 4, Name: "threshold"},
		{Zone: 5, Name: "anaerobic"},
	}
	for i := range zones {
		zones[i].MinBPM = int(math.Round(float64(maxHR) * float64(bounds[i]) / 100))
		if i+1 < len(bounds) {
			zones[i].MaxBPM = int(math.Round(float64(maxHR)*float64(bounds[i+1])/100)) - 1
		}
	}
	end := duration
	if end <= 0 && len(hr) > 0 {
		end = float64(hr[len(hr)-1].Second)
	}
	var total float64
	for i, sample := range hr {
		next := end
		if i+1 < len(hr) {
			next = float64(hr[i+1].Second)
		}
		dt := next - float64(sample.Second)
		if dt <= 0 || dt > 600 {
			continue
		}
		z := zoneFor(zones, sample.BPM)
		if z < 0 {
			continue
		}
		zones[z].Seconds += dt
		total += dt
	}
	if total > 0 {
		for i := range zones {
			zones[i].Seconds = round1(zones[i].Seconds)
			zones[i].Percent = round1(zones[i].Seconds / total * 100)
		}
	}
	return zones, "percent_of_max_hr", maxHR
}

func zoneFor(zones []HRZone, bpm int) int {
	for i := len(zones) - 1; i >= 0; i-- {
		if bpm >= zones[i].MinBPM {
			return i
		}
	}
	return -1
}
