package zepp

import (
	"strings"
	"testing"
	"time"
)

func TestParseWorkoutTrackCumulativeSeries(t *testing.T) {
	start := time.Unix(1756000000, 0).UTC()
	track := ParseWorkoutTrack(map[string]any{"data": map[string]any{
		"time":               "0;10;10",
		"longitude_latitude": "100000000,200000000;10000000,10000000;-10000000,-10000000",
		"altitude":           "0;100000;100000",
		"heart_rate":         "0,100;10,5",
		"gait":               "0,1.1,170;10,0,175",
		"power":              "0,200;10,10",
	}}, "1756000000", "run.mi.com", start)
	if !track.HasGPS || len(track.Points) != 3 {
		t.Fatalf("track = %+v", track)
	}
	first, last := track.Points[0], track.Points[2]
	if first.Latitude != 1 || first.Longitude != 2 || last.Latitude != 1 || last.Longitude != 2 {
		t.Fatalf("coordinates = %+v / %+v", first, last)
	}
	if first.HeartRate != 100 || last.HeartRate != 105 || first.Cadence != 170 || last.Cadence != 175 || last.PowerW != 210 {
		t.Fatalf("series = %+v / %+v", first, last)
	}
	if !last.Timestamp.Equal(start.Add(20 * time.Second)) {
		t.Fatalf("timestamp = %v", last.Timestamp)
	}
	gpx, err := track.GPX()
	if err != nil || !strings.Contains(gpx, `lon="2.0000000"`) || !strings.Contains(gpx, "<hr>105</hr>") {
		t.Fatalf("gpx err=%v: %s", err, gpx)
	}
}

func TestGPXRequiresGPS(t *testing.T) {
	track := ParseWorkoutTrack(map[string]any{"data": map[string]any{"heart_rate": "0,90;10,2"}}, "1", "", time.Time{})
	if _, err := track.GPX(); err == nil {
		t.Fatal("expected no-GPS error")
	}
}
