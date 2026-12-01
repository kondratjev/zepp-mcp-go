package tools

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/kondratjev/zepp-mcp-go/internal/api"
	"github.com/kondratjev/zepp-mcp-go/internal/zepp"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type emptyInput struct{}

type windowError struct{ message string }

func (e *windowError) Error() string { return e.message }

func readOnly() *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true}
}

func writeNonIdempotent() *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{ReadOnlyHint: false, IdempotentHint: false}
}

func RegisterAll(s *api.Server) {
	registerAuth(s)
	registerMeasurements(s)
	registerWorkoutHistory(s)
	registerDevices(s)
	registerWorkoutTracks(s)
	registerHealth(s)
	registerBody(s)
	registerAnalytics(s)
	registerRaw(s)
	registerExport(s)
}

func loadWindow(ctx context.Context, s *api.Server, since, until string, defaultDays int) (*zepp.Snapshot, string, string, error) {
	from, to, err := parseWindow(since, until, defaultDays, time.Now())
	if err != nil {
		return nil, "", "", &windowError{message: err.Error()}
	}
	snap, err := s.Snapshot(ctx, false)
	if err != nil {
		return nil, "", "", err
	}
	return snap, from, to, nil
}

func parseWindow(since, until string, defaultDays int, now time.Time) (string, string, error) {
	to := now
	if strings.TrimSpace(until) != "" {
		var err error
		to, err = parseDate(until)
		if err != nil {
			return "", "", err
		}
	}
	from := to.AddDate(0, 0, -(defaultDays - 1))
	if strings.TrimSpace(since) != "" {
		var err error
		from, err = parseDate(since)
		if err != nil {
			return "", "", err
		}
	}
	if from.After(to) {
		return "", "", fmt.Errorf("since must be before until")
	}
	return from.Format("2006-01-02"), to.Format("2006-01-02"), nil
}

func parseRange(from, to string) (string, string, error) {
	f, err := parseDate(from)
	if err != nil {
		return "", "", err
	}
	t, err := parseDate(to)
	if err != nil {
		return "", "", err
	}
	if f.After(t) {
		return "", "", fmt.Errorf("from must be before to")
	}
	return f.Format("2006-01-02"), t.Format("2006-01-02"), nil
}

func parseDate(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, value); err == nil {
			return t, nil
		}
	}
	if t, err := time.Parse("2006-01-02", value); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("invalid time %q", value)
}

func inRange(date, from, to string) bool { return date >= from && date <= to }

func filterDailies(rows []zepp.Daily, from, to string) []zepp.Daily {
	out := make([]zepp.Daily, 0, len(rows))
	for _, row := range rows {
		if inRange(row.Date, from, to) {
			out = append(out, row)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date > out[j].Date })
	return out
}

func filterSnapshot(snap *zepp.Snapshot, from, to string) zepp.Snapshot {
	out := zepp.Snapshot{UserID: snap.UserID, Days: snap.Days, FetchedAt: snap.FetchedAt}
	for _, d := range snap.Dailies {
		if inRange(d.Date, from, to) {
			out.Dailies = append(out.Dailies, d)
		}
	}
	for _, s := range snap.Sleep {
		if inRange(s.Date, from, to) {
			out.Sleep = append(out.Sleep, s)
		}
	}
	for _, b := range snap.Body {
		if inRange(b.Date, from, to) {
			out.Body = append(out.Body, b)
		}
	}
	return out
}

func page[T any](rows []T, limit, offset, max int) []T {
	if limit <= 0 {
		limit = 100
	}
	if limit > max {
		limit = max
	}
	if offset < 0 {
		offset = 0
	}
	if offset > len(rows) {
		offset = len(rows)
	}
	end := offset + limit
	if end > len(rows) {
		end = len(rows)
	}
	return rows[offset:end]
}

func counts(snap *zepp.Snapshot) map[string]int {
	return map[string]int{"daily": len(snap.Dailies), "sleep": len(snap.Sleep), "heart_rate": len(snap.HeartRate), "workouts": len(snap.Workouts), "body": len(snap.Body)}
}

func snapshotError(err error) (*mcp.CallToolResult, any, error) {
	if err == nil {
		return nil, nil, nil
	}
	var windowErr *windowError
	if errors.As(err, &windowErr) {
		return api.ErrorResult("invalid_time", windowErr.Error(), "Use RFC3339 timestamps or YYYY-MM-DD dates.")
	}
	code, hint := "sync_failed", "Call setup_credentials with an apptoken copied from user.huami.com."
	if strings.Contains(strings.ToLower(err.Error()), "unknown profile") {
		code = "unknown_profile"
	}
	return api.ErrorResult(code, err.Error(), hint)
}
