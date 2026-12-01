package zepp

import (
	"fmt"
	"math"
	"sort"
	"time"
)

type Sample struct {
	Date  string
	Value float64
}

var Metrics = map[string]bool{
	"steps": true, "distance_m": true, "active_kcal": true,
	"sleep_minutes": true, "resting_hr": true,
	"weight_kg": true, "body_fat_pct": true, "muscle_pct": true,
}

func Series(s Snapshot, metric string) []Sample {
	var out []Sample
	switch metric {
	case "steps", "distance_m", "active_kcal", "resting_hr":
		for _, d := range s.Dailies {
			v := map[string]float64{
				"steps": float64(d.Steps), "distance_m": d.DistanceM,
				"active_kcal": d.ActiveKcal, "resting_hr": float64(d.RestingHR),
			}[metric]
			if v > 0 {
				out = append(out, Sample{Date: d.Date, Value: v})
			}
		}
	case "sleep_minutes":
		for _, x := range s.Sleep {
			if x.DurationMinutes > 0 {
				out = append(out, Sample{Date: x.Date, Value: float64(x.DurationMinutes)})
			}
		}
	case "weight_kg", "body_fat_pct", "muscle_pct":
		for _, b := range s.Body {
			v := map[string]float64{"weight_kg": b.WeightKg, "body_fat_pct": b.BodyFatPct, "muscle_pct": b.MusclePct}[metric]
			if v > 0 {
				out = append(out, Sample{Date: b.Date, Value: v})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out
}

func BuildTrend(s Snapshot, metric string) (Trend, error) {
	if !Metrics[metric] {
		return Trend{}, fmt.Errorf("unknown metric %q", metric)
	}
	return BuildTrendSamples(metric, Series(s, metric)), nil
}

func BuildTrendSamples(metric string, samples []Sample) Trend {
	sort.Slice(samples, func(i, j int) bool { return samples[i].Date < samples[j].Date })
	t := Trend{Metric: metric, Points: []TrendPoint{}}
	for _, sample := range samples {
		day, err := time.Parse("2006-01-02", sample.Date)
		if err != nil {
			continue
		}
		weekday := int(day.Weekday())
		if weekday == 0 {
			weekday = 7
		}
		start := day.AddDate(0, 0, -(weekday - 1)).Format("2006-01-02")
		n := len(t.Points)
		if n > 0 && t.Points[n-1].Start == start {
			t.Points[n-1].Value = sample.Value
			t.Points[n-1].Count++
			continue
		}
		t.Points = append(t.Points, TrendPoint{Start: start, Value: sample.Value, Count: 1})
	}
	t.Count = len(samples)
	if len(samples) == 0 {
		return t
	}
	first, last := samples[0].Value, samples[len(samples)-1].Value
	minV, maxV, sum := first, first, 0.0
	for _, s := range samples {
		if s.Value < minV {
			minV = s.Value
		}
		if s.Value > maxV {
			maxV = s.Value
		}
		sum += s.Value
	}
	change := last - first
	avg := sum / float64(len(samples))
	t.First, t.Last, t.Change = &first, &last, &change
	t.Min, t.Max, t.Avg = &minV, &maxV, &avg
	t.SlopePerWeek = slope(t.Points)
	return t
}

func slope(points []TrendPoint) *float64 {
	if len(points) < 2 {
		return nil
	}
	base, err := time.Parse("2006-01-02", points[0].Start)
	if err != nil {
		return nil
	}
	var sx, sy, sxx, sxy float64
	for _, p := range points {
		d, err := time.Parse("2006-01-02", p.Start)
		if err != nil {
			return nil
		}
		x := d.Sub(base).Hours() / (24 * 7)
		sx += x
		sy += p.Value
		sxx += x * x
		sxy += x * p.Value
	}
	n := float64(len(points))
	den := n*sxx - sx*sx
	if den == 0 {
		return nil
	}
	v := (n*sxy - sx*sy) / den
	return &v
}

func average(samples []Sample, from, to string) (float64, bool) {
	var sum float64
	var n int
	for _, s := range samples {
		if s.Date >= from && s.Date <= to {
			sum += s.Value
			n++
		}
	}
	if n == 0 {
		return 0, false
	}
	return sum / float64(n), true
}

func ComparePeriods(s Snapshot, from1, to1, from2, to2 string) CompareResult {
	out := CompareResult{FromDate: from1 + ".." + to1, ToDate: from2 + ".." + to2}
	names := make([]string, 0, len(Metrics))
	for name := range Metrics {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		samples := Series(s, name)
		a, okA := average(samples, from1, to1)
		b, okB := average(samples, from2, to2)
		d := MetricDelta{Metric: name, From: floatPtr(a, okA), To: floatPtr(b, okB)}
		if okA && okB {
			delta := b - a
			d.Delta = &delta
			if a != 0 {
				pct := delta / math.Abs(a) * 100
				d.Pct = &pct
			}
		}
		out.Metrics = append(out.Metrics, d)
	}
	return out
}
