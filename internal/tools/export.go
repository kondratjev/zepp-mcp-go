package tools

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kondratjev/zepp-mcp-go/internal/api"
	"github.com/kondratjev/zepp-mcp-go/internal/zepp"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type exportInput struct {
	Dataset string `json:"dataset"`
	Format  string `json:"format,omitempty"`
	Since   string `json:"since,omitempty"`
	Until   string `json:"until,omitempty"`
	Limit   int    `json:"limit,omitempty"`
}

func registerExport(s *api.Server) {
	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "export_data", Description: "Read-only. Export daily, sleep, heart-rate, workout or body rows as CSV or JSON.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in exportInput) (*mcp.CallToolResult, any, error) {
		if in.Dataset != "daily" && in.Dataset != "sleep" && in.Dataset != "heart_rate" && in.Dataset != "workouts" && in.Dataset != "body" {
			return api.ErrorResult("invalid_dataset", "unknown dataset "+in.Dataset, "Use daily, sleep, heart_rate, workouts or body.")
		}
		snap, from, to, err := loadWindow(ctx, s, in.Since, in.Until, 365)
		if err != nil {
			return snapshotError(err)
		}
		limit := in.Limit
		if limit <= 0 {
			limit = 5000
		}
		if limit > 20000 {
			limit = 20000
		}
		rows := exportRows(snap, in.Dataset, from, to, limit)
		format := strings.ToLower(strings.TrimSpace(in.Format))
		if format == "" {
			format = "csv"
		}
		if format == "json" {
			b, _ := json.Marshal(rows)
			return api.ToolResult(map[string]any{"dataset": in.Dataset, "format": "json", "count": len(rows), "content": string(b)})
		}
		if format != "csv" {
			return api.ErrorResult("invalid_format", "format must be csv or json", "")
		}
		content, err := toCSV(rows)
		if err != nil {
			return api.ErrorResult("export_failed", err.Error(), "")
		}
		return api.ToolResult(map[string]any{"dataset": in.Dataset, "format": "csv", "count": len(rows), "content": content})
	})
}

func exportRows(snap *zepp.Snapshot, dataset, from, to string, limit int) []map[string]any {
	var rows []map[string]any
	switch dataset {
	case "daily":
		for _, d := range filterDailies(snap.Dailies, from, to) {
			rows = append(rows, map[string]any{"date": d.Date, "steps": d.Steps, "distance_m": d.DistanceM, "active_kcal": d.ActiveKcal, "resting_hr": d.RestingHR})
		}
	case "sleep":
		for _, s := range snap.Sleep {
			if inRange(s.Date, from, to) {
				rows = append(rows, map[string]any{"date": s.Date, "start_at": s.StartAt, "end_at": s.EndAt, "duration_minutes": s.DurationMinutes, "deep_minutes": s.DeepMinutes, "light_minutes": s.LightMinutes, "rem_minutes": s.REMMinutes, "awake_minutes": s.AwakeMinutes, "score": s.Score, "resting_hr": s.RestingHR})
			}
		}
	case "heart_rate":
		for _, h := range snap.HeartRate {
			if inRange(h.Date, from, to) {
				rows = append(rows, map[string]any{"timestamp": h.Timestamp, "date": h.Date, "minute": h.Minute, "bpm": h.BPM, "sample_type": h.SampleType})
			}
		}
	case "workouts":
		for _, w := range snap.Workouts {
			if inRange(w.StartAt.Format("2006-01-02"), from, to) {
				rows = append(rows, map[string]any{"id": w.ID, "type": w.Type, "start_at": w.StartAt, "duration_minutes": w.DurationMin, "distance_m": w.DistanceM, "calories_kcal": w.CaloriesKcal, "avg_heart_rate_bpm": w.AvgHR, "max_heart_rate_bpm": w.MaxHR})
			}
		}
	case "body":
		for _, b := range snap.Body {
			if inRange(b.Date, from, to) {
				rows = append(rows, map[string]any{"timestamp": b.Timestamp, "date": b.Date, "weight_kg": b.WeightKg, "bmi": b.BMI, "body_fat_pct": b.BodyFatPct, "muscle_pct": b.MusclePct, "body_water_pct": b.WaterPct, "bone_mass_kg": b.BoneMassKg, "visceral_fat": b.VisceralFat, "bmr": b.BMR, "metabolic_age": b.MetabolicAge})
			}
		}
	}
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	return rows
}

func toCSV(rows []map[string]any) (string, error) {
	if len(rows) == 0 {
		return "", nil
	}
	headers := make([]string, 0, len(rows[0]))
	for k := range rows[0] {
		headers = append(headers, k)
	}
	sort.Strings(headers)
	var b strings.Builder
	w := csv.NewWriter(&b)
	if err := w.Write(headers); err != nil {
		return "", err
	}
	for _, row := range rows {
		record := make([]string, len(headers))
		for i, h := range headers {
			record[i] = csvValue(row[h])
		}
		if err := w.Write(record); err != nil {
			return "", err
		}
	}
	w.Flush()
	return b.String(), w.Error()
}

func csvValue(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case time.Time:
		return x.UTC().Format(time.RFC3339)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case bool:
		return strconv.FormatBool(x)
	case nil:
		return ""
	default:
		b, _ := json.Marshal(x)
		return string(b)
	}
}
