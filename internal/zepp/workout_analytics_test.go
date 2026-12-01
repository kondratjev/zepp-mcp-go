package zepp

import (
	"testing"
	"time"
)

func TestParseWorkoutAnalytics(t *testing.T) {
	detail := map[string]any{"data": map[string]any{
		"time":               "0;300;300;300",
		"distance":           "0;1000;2000;3000",
		"heart_rate":         "0,140;300,10;300,10",
		"altitude":           "0;1000;-500;1000",
		"longitude_latitude": "0,0;100,100;100,100;100,100",
	}}
	workout := Workout{ID: "w1", Source: "run.mi.com", Type: "run", StartAt: time.Unix(1756000000, 0).UTC(), MaxHR: 200, AvgHR: 150}
	a, err := ParseWorkoutAnalytics(detail, workout, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if a.DistanceM != 3000 || a.DurationSec != 900 || len(a.Splits) != 3 {
		t.Fatalf("summary = %+v", a)
	}
	if a.Splits[0].PaceSecPerKm != 300 || a.Splits[1].AvgHR != 150 {
		t.Fatalf("splits = %+v", a.Splits)
	}
	if a.ElevationGainM != 25 || a.MaxHRUsed != 200 || a.HRZoneBasis != "percent_of_max_hr" {
		t.Fatalf("zones = %+v", a)
	}
	if len(a.Zones) != 5 || a.Zones[2].Seconds != 600 || a.Zones[3].Seconds != 300 {
		t.Fatalf("zone times = %+v", a.Zones)
	}
}
