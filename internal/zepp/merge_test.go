package zepp

import (
	"testing"
	"time"
)

func TestMergeSnapshotsKeepsHistoryAndReplacesOverlap(t *testing.T) {
	now := time.Now().UTC()
	previous := Snapshot{
		UserID:    "777",
		Dailies:   []Daily{{Date: "2020-01-01", Steps: 100}},
		HeartRate: []HeartRate{{Timestamp: now, Minute: 5, BPM: 60}},
		Workouts:  []Workout{{ID: "w1", StartAt: now}},
		Body:      []Body{{Timestamp: now, WeightKg: 80}},
		Raw:       map[string]any{"band": "old"},
		FetchedAt: now.Add(-time.Hour),
		Days:      2200,
	}
	recent := Snapshot{
		UserID:    "777",
		Dailies:   []Daily{{Date: "2020-01-01", Steps: 200}, {Date: "2020-01-02", Steps: 300}},
		HeartRate: []HeartRate{{Timestamp: now, Minute: 5, BPM: 65}},
		Workouts:  []Workout{{ID: "w1", StartAt: now, CaloriesKcal: 200}},
		Body:      []Body{{Timestamp: now, WeightKg: 79}},
		Raw:       map[string]any{"band": "new"},
		FetchedAt: now,
		Days:      2200,
	}
	got := MergeSnapshots(previous, recent)
	if len(got.Dailies) != 2 || got.Dailies[0].Steps != 200 || got.Dailies[1].Steps != 300 {
		t.Fatalf("dailies = %+v", got.Dailies)
	}
	if len(got.HeartRate) != 1 || got.HeartRate[0].BPM != 65 {
		t.Fatalf("heart rate = %+v", got.HeartRate)
	}
	if len(got.Workouts) != 1 || got.Workouts[0].CaloriesKcal != 200 {
		t.Fatalf("workouts = %+v", got.Workouts)
	}
	if len(got.Body) != 1 || got.Body[0].WeightKg != 79 {
		t.Fatalf("body = %+v", got.Body)
	}
	if got.Raw["band"] != "new" || !got.FetchedAt.Equal(now) {
		t.Fatalf("metadata = %+v", got)
	}
}
