package zepp

import (
	"errors"
	"math"
	"testing"
)

func TestSeries(t *testing.T) {
	snap := Snapshot{
		Dailies: []Daily{
			{Date: "2026-11-02", Steps: 0, DistanceM: 0, ActiveKcal: 0, RestingHR: 0},
			{Date: "2026-11-01", Steps: 100, DistanceM: 1500, ActiveKcal: 30, RestingHR: 50},
		},
		Sleep: []Sleep{
			{Date: "2026-11-02", DurationMinutes: 0},
			{Date: "2026-11-01", DurationMinutes: 420},
		},
		Body: []Body{
			{Date: "2026-11-02", WeightKg: 0, BodyFatPct: 0, MusclePct: 0},
			{Date: "2026-11-01", WeightKg: 80, BodyFatPct: 20, MusclePct: 55},
		},
	}
	tests := []struct {
		metric string
		want   []Sample
	}{
		{metric: "steps", want: []Sample{{Date: "2026-11-01", Value: 100}}},
		{metric: "distance_m", want: []Sample{{Date: "2026-11-01", Value: 1500}}},
		{metric: "active_kcal", want: []Sample{{Date: "2026-11-01", Value: 30}}},
		{metric: "resting_hr", want: []Sample{{Date: "2026-11-01", Value: 50}}},
		{metric: "sleep_minutes", want: []Sample{{Date: "2026-11-01", Value: 420}}},
		{metric: "weight_kg", want: []Sample{{Date: "2026-11-01", Value: 80}}},
		{metric: "body_fat_pct", want: []Sample{{Date: "2026-11-01", Value: 20}}},
		{metric: "muscle_pct", want: []Sample{{Date: "2026-11-01", Value: 55}}},
		{metric: "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.metric, func(t *testing.T) {
			got := Series(snap, tt.metric)
			if len(got) != len(tt.want) {
				t.Fatalf("Series() = %+v, want %+v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("Series()[%d] = %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestBuildTrendSamples(t *testing.T) {
	samples := []Sample{
		{Date: "2026-11-09", Value: 30},
		{Date: "2026-11-02", Value: 10},
		{Date: "2026-11-04", Value: 20},
	}
	trend := BuildTrendSamples("steps", samples)
	if trend.Metric != "steps" || trend.Count != 3 {
		t.Fatalf("trend = %+v", trend)
	}
	if len(trend.Points) != 2 {
		t.Fatalf("points = %+v", trend.Points)
	}
	first := trend.Points[0]
	if first.Start != "2026-11-02" || first.Value != 20 || first.Count != 2 {
		t.Fatalf("first point = %+v", first)
	}
	if *trend.First != 10 || *trend.Last != 30 || *trend.Change != 20 {
		t.Fatalf("summary = %+v", trend)
	}
	if *trend.Min != 10 || *trend.Max != 30 || *trend.Avg != 20 {
		t.Fatalf("range = %+v", trend)
	}
	if trend.SlopePerWeek == nil || math.Abs(*trend.SlopePerWeek-10) > 1e-9 {
		t.Fatalf("slope = %v", trend.SlopePerWeek)
	}
}

func TestBuildTrendSamplesEmptyAndInvalid(t *testing.T) {
	empty := BuildTrendSamples("steps", nil)
	if empty.Points == nil || len(empty.Points) != 0 || empty.Count != 0 || empty.First != nil {
		t.Fatalf("empty = %+v", empty)
	}
	single := BuildTrendSamples("steps", []Sample{{Date: "2026-11-02", Value: 10}})
	if single.SlopePerWeek != nil || *single.First != 10 || *single.Last != 10 {
		t.Fatalf("single = %+v", single)
	}
	withInvalid := BuildTrendSamples("steps", []Sample{{Date: "bad", Value: 1}, {Date: "2026-11-02", Value: 10}})
	if len(withInvalid.Points) != 1 || withInvalid.Count != 2 {
		t.Fatalf("invalid date handling = %+v", withInvalid)
	}
}

func TestBuildTrendUnknownMetric(t *testing.T) {
	if _, err := BuildTrend(Snapshot{}, "bogus"); err == nil {
		t.Fatal("expected unknown metric error")
	}
}

func TestAverage(t *testing.T) {
	samples := []Sample{
		{Date: "2026-10-31", Value: 100},
		{Date: "2026-11-01", Value: 100},
		{Date: "2026-11-02", Value: 200},
		{Date: "2026-11-03", Value: 300},
	}
	tests := []struct {
		name   string
		from   string
		to     string
		want   float64
		wantOK bool
	}{
		{name: "inclusive range", from: "2026-11-01", to: "2026-11-02", want: 150, wantOK: true},
		{name: "single day", from: "2026-11-03", to: "2026-11-03", want: 300, wantOK: true},
		{name: "outside", from: "2025-01-01", to: "2025-12-31", wantOK: false},
		{name: "reversed", from: "2026-11-03", to: "2026-11-01", wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := average(samples, tt.from, tt.to)
			if ok != tt.wantOK {
				t.Fatalf("average() ok = %v, want %v", ok, tt.wantOK)
			}
			if ok && got != tt.want {
				t.Fatalf("average() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestComparePeriods(t *testing.T) {
	snap := Snapshot{
		Dailies: []Daily{
			{Date: "2026-11-01", Steps: 100},
			{Date: "2026-11-02", Steps: 200},
			{Date: "2026-11-08", Steps: 300},
		},
		Body: []Body{{Date: "2026-11-01", WeightKg: 80}},
	}
	got := ComparePeriods(snap, "2026-11-01", "2026-11-07", "2026-11-08", "2026-11-14")
	if got.FromDate != "2026-11-01..2026-11-07" || got.ToDate != "2026-11-08..2026-11-14" {
		t.Fatalf("periods = %+v", got)
	}
	if len(got.Metrics) != len(Metrics) {
		t.Fatalf("metric count = %d, want %d", len(got.Metrics), len(Metrics))
	}
	names := make([]string, 0, len(got.Metrics))
	for _, m := range got.Metrics {
		names = append(names, m.Metric)
		if m.Metric == "steps" {
			if m.From == nil || *m.From != 150 || m.To == nil || *m.To != 300 {
				t.Fatalf("steps = %+v", m)
			}
			if m.Delta == nil || *m.Delta != 150 || m.Pct == nil || *m.Pct != 100 {
				t.Fatalf("steps delta = %+v", m)
			}
		}
		if m.Metric == "weight_kg" {
			if m.From == nil || *m.From != 80 || m.To != nil || m.Delta != nil || m.Pct != nil {
				t.Fatalf("weight = %+v", m)
			}
		}
	}
	for i := 1; i < len(names); i++ {
		if names[i-1] > names[i] {
			t.Fatalf("metrics not sorted: %v", names)
		}
	}
}

func TestFloatPtrNonZeroFmtErr(t *testing.T) {
	if floatPtr(1.26, false) != nil {
		t.Fatal("floatPtr(false) should be nil")
	}
	got := floatPtr(1.26, true)
	if got == nil || *got != 1.3 {
		t.Fatalf("floatPtr() = %v", got)
	}
	if v, ok := nonZero(0); ok || v != 0 {
		t.Fatalf("nonZero(0) = %v, %v", v, ok)
	}
	if v, ok := nonZero(1.5); !ok || v != 1.5 {
		t.Fatalf("nonZero(1.5) = %v, %v", v, ok)
	}
	sentinel := errors.New("boom")
	err := fmtErr("sync", sentinel)
	if !errors.Is(err, sentinel) || err.Error() != "zepp sync: boom" {
		t.Fatalf("fmtErr() = %v", err)
	}
}

func TestSlopeRejectsInvalidPoints(t *testing.T) {
	if slope(nil) != nil || slope([]TrendPoint{{Start: "2026-11-02", Value: 1}}) != nil {
		t.Fatal("slope should be nil for fewer than two points")
	}
	if slope([]TrendPoint{{Start: "bad", Value: 1}, {Start: "2026-11-09", Value: 2}}) != nil {
		t.Fatal("slope should be nil for an invalid start date")
	}
}
