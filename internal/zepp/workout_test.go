package zepp

import (
	"context"
	"strings"
	"testing"
)

func TestTrainingEffectBand(t *testing.T) {
	tests := []struct {
		value float64
		want  string
	}{
		{value: 0.9, want: "no effect"},
		{value: 1, want: "minor"},
		{value: 1.9, want: "minor"},
		{value: 2, want: "maintaining"},
		{value: 3, want: "improving"},
		{value: 4, want: "highly improving"},
		{value: 5, want: "overreaching"},
		{value: 9, want: "overreaching"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := trainingEffectBand(tt.value); got != tt.want {
				t.Fatalf("trainingEffectBand(%v) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

func TestWorkoutDetailRequiresTrackID(t *testing.T) {
	c := NewClient(Credentials{})
	if _, err := c.WorkoutDetail(context.Background(), "", ""); err == nil || !strings.Contains(err.Error(), "track_id is required") {
		t.Fatalf("WorkoutDetail() error = %v", err)
	}
}
