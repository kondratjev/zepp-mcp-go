package zepp

import (
	"fmt"
	"sort"
)

// MergeSnapshots combines an older full snapshot with an incremental refresh.
func MergeSnapshots(previous, recent Snapshot) Snapshot {
	out := recent
	out.Dailies = mergeBy(previous.Dailies, recent.Dailies, func(d Daily) string { return d.Date })
	sort.Slice(out.Dailies, func(i, j int) bool { return out.Dailies[i].Date < out.Dailies[j].Date })
	out.Sleep = mergeBy(previous.Sleep, recent.Sleep, func(s Sleep) string { return s.Date })
	sort.Slice(out.Sleep, func(i, j int) bool { return out.Sleep[i].Date < out.Sleep[j].Date })
	out.HeartRate = mergeBy(previous.HeartRate, recent.HeartRate, func(h HeartRate) string {
		return fmt.Sprintf("%d|%d", h.Timestamp.Unix(), h.Minute)
	})
	sort.Slice(out.HeartRate, func(i, j int) bool { return out.HeartRate[i].Timestamp.Before(out.HeartRate[j].Timestamp) })
	out.Workouts = mergeBy(previous.Workouts, recent.Workouts, func(w Workout) string {
		if w.ID != "" {
			return w.ID
		}
		return fmt.Sprintf("%d", w.StartAt.Unix())
	})
	sort.Slice(out.Workouts, func(i, j int) bool { return out.Workouts[i].StartAt.After(out.Workouts[j].StartAt) })
	out.Body = mergeBy(previous.Body, recent.Body, func(b Body) string { return fmt.Sprintf("%d", b.Timestamp.UnixNano()) })
	sort.Slice(out.Body, func(i, j int) bool { return out.Body[i].Timestamp.After(out.Body[j].Timestamp) })
	out.Raw = map[string]any{}
	for k, v := range previous.Raw {
		out.Raw[k] = v
	}
	for k, v := range recent.Raw {
		out.Raw[k] = v
	}
	out.FetchedAt = recent.FetchedAt
	out.Days = recent.Days
	out.UserID = recent.UserID
	return out
}

func mergeBy[T any](previous, recent []T, key func(T) string) []T {
	index := make(map[string]T, len(previous)+len(recent))
	for _, row := range previous {
		index[key(row)] = row
	}
	for _, row := range recent {
		index[key(row)] = row
	}
	out := make([]T, 0, len(index))
	for _, row := range index {
		out = append(out, row)
	}
	return out
}
