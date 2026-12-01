package tools

import (
	"context"
	"math"
	"sort"

	"github.com/kondratjev/zepp-mcp-go/internal/api"
	"github.com/kondratjev/zepp-mcp-go/internal/zepp"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type windowInput struct {
	Since string `json:"since,omitempty"`
	Until string `json:"until,omitempty"`
}

type heartInput struct {
	windowInput
	Limit  int `json:"limit,omitempty"`
	Offset int `json:"offset,omitempty"`
}

func registerMeasurements(s *api.Server) {
	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_daily_summary", Description: "Read-only. Daily steps, distance and active calories for a date range, newest first.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in windowInput) (*mcp.CallToolResult, any, error) {
		snap, from, to, err := loadWindow(ctx, s, in.Since, in.Until, 30)
		if err != nil {
			return snapshotError(err)
		}
		rows := filterDailies(snap.Dailies, from, to)
		totals := map[string]float64{}
		for _, d := range rows {
			totals["steps"] += float64(d.Steps)
			totals["distance_m"] += d.DistanceM
			totals["active_kcal"] += d.ActiveKcal
		}
		return api.ToolResult(map[string]any{"since": from, "until": to, "days": rows, "count": len(rows), "totals": totals})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_sleep", Description: "Read-only. Sleep sessions with duration, stages, score and resting heart rate.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in windowInput) (*mcp.CallToolResult, any, error) {
		snap, from, to, err := loadWindow(ctx, s, in.Since, in.Until, 30)
		if err != nil {
			return snapshotError(err)
		}
		var rows []zepp.Sleep
		for _, x := range snap.Sleep {
			if inRange(x.Date, from, to) {
				rows = append(rows, x)
			}
		}
		return api.ToolResult(map[string]any{"since": from, "until": to, "sleep": rows, "count": len(rows)})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_heart_rate", Description: "Read-only. Resting and minute-level passive heart rate, newest first.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in heartInput) (*mcp.CallToolResult, any, error) {
		snap, from, to, err := loadWindow(ctx, s, in.Since, in.Until, 7)
		if err != nil {
			return snapshotError(err)
		}
		var rows []zepp.HeartRate
		for _, x := range snap.HeartRate {
			if inRange(x.Date, from, to) {
				rows = append(rows, x)
			}
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].Timestamp.After(rows[j].Timestamp) })
		total := len(rows)
		rows = page(rows, in.Limit, in.Offset, 500)
		return api.ToolResult(map[string]any{"since": from, "until": to, "heart_rate": rows, "count": len(rows), "total": total})
	})
}

func registerBody(s *api.Server) {
	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_body_measurements", Description: "Read-only. Weight and body-composition records from Zepp scale data.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in windowInput) (*mcp.CallToolResult, any, error) {
		snap, from, to, err := loadWindow(ctx, s, in.Since, in.Until, 365)
		if err != nil {
			return snapshotError(err)
		}
		var rows []zepp.Body
		for _, x := range snap.Body {
			if inRange(x.Date, from, to) {
				rows = append(rows, x)
			}
		}
		return api.ToolResult(map[string]any{"since": from, "until": to, "measurements": rows, "count": len(rows)})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_body_composition_summary", Description: "Read-only. Latest, oldest, average and change for weight and BIA body composition, with derived fat, muscle and water masses.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in windowInput) (*mcp.CallToolResult, any, error) {
		snap, from, to, err := loadWindow(ctx, s, in.Since, in.Until, 365)
		if err != nil {
			return snapshotError(err)
		}
		var rows []zepp.Body
		for _, x := range snap.Body {
			if inRange(x.Date, from, to) {
				rows = append(rows, x)
			}
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].Date < rows[j].Date })
		result := map[string]any{"since": from, "until": to, "count": len(rows)}
		if len(rows) == 0 {
			result["latest"] = nil
			return api.ToolResult(result)
		}
		oldest, latest := rows[0], rows[len(rows)-1]
		result["oldest"] = bodyComposition(oldest)
		result["latest"] = bodyComposition(latest)
		result["averages"] = bodyAverages(rows)
		result["change"] = bodyChanges(oldest, latest)
		result["note"] = "Derived masses use weight × percentage / 100; old BIA records may only have percentages."
		return api.ToolResult(result)
	})
}

func bodyComposition(b zepp.Body) map[string]any {
	out := map[string]any{"date": b.Date, "weight_kg": b.WeightKg}
	if !b.Timestamp.IsZero() {
		out["timestamp"] = b.Timestamp
	}
	if b.BMI > 0 {
		out["bmi"] = b.BMI
	}
	if v, ok := derivedMass(b.WeightKg, b.BodyFatPct); ok {
		out["body_fat_pct"] = b.BodyFatPct
		out["fat_mass_kg"] = v
	}
	if v, ok := derivedMass(b.WeightKg, b.MusclePct); ok {
		out["muscle_pct"] = b.MusclePct
		out["muscle_mass_kg"] = v
	}
	if v, ok := derivedMass(b.WeightKg, b.WaterPct); ok {
		out["body_water_pct"] = b.WaterPct
		out["body_water_kg"] = v
	}
	if b.BoneMassKg > 0 {
		out["bone_mass_kg"] = b.BoneMassKg
	}
	if b.VisceralFat > 0 {
		out["visceral_fat"] = b.VisceralFat
	}
	if b.BMR > 0 {
		out["bmr"] = b.BMR
	}
	if b.MetabolicAge > 0 {
		out["metabolic_age"] = b.MetabolicAge
	}
	return out
}

func bodyAverages(rows []zepp.Body) map[string]any {
	out := map[string]any{}
	metrics := map[string]func(zepp.Body) float64{
		"weight_kg":      func(b zepp.Body) float64 { return b.WeightKg },
		"bmi":            func(b zepp.Body) float64 { return b.BMI },
		"body_fat_pct":   func(b zepp.Body) float64 { return b.BodyFatPct },
		"body_water_pct": func(b zepp.Body) float64 { return b.WaterPct },
		"muscle_pct":     func(b zepp.Body) float64 { return b.MusclePct },
		"bone_mass_kg":   func(b zepp.Body) float64 { return b.BoneMassKg },
		"visceral_fat":   func(b zepp.Body) float64 { return float64(b.VisceralFat) },
		"bmr":            func(b zepp.Body) float64 { return float64(b.BMR) },
		"metabolic_age":  func(b zepp.Body) float64 { return float64(b.MetabolicAge) },
		"fat_mass_kg": func(b zepp.Body) float64 {
			v, _ := derivedMass(b.WeightKg, b.BodyFatPct)
			return v
		},
		"muscle_mass_kg": func(b zepp.Body) float64 {
			v, _ := derivedMass(b.WeightKg, b.MusclePct)
			return v
		},
		"body_water_kg": func(b zepp.Body) float64 {
			v, _ := derivedMass(b.WeightKg, b.WaterPct)
			return v
		},
	}
	for name, value := range metrics {
		if avg, ok := bodyAverage(rows, value); ok {
			out[name] = roundTool1(avg)
		}
	}
	return out
}

func bodyChanges(oldest, latest zepp.Body) map[string]any {
	out := map[string]any{}
	add := func(name string, before, after float64) {
		if before > 0 && after > 0 {
			out[name] = roundTool1(after - before)
		}
	}
	add("weight_kg", oldest.WeightKg, latest.WeightKg)
	add("body_fat_pct", oldest.BodyFatPct, latest.BodyFatPct)
	add("muscle_pct", oldest.MusclePct, latest.MusclePct)
	add("body_water_pct", oldest.WaterPct, latest.WaterPct)
	add("bone_mass_kg", oldest.BoneMassKg, latest.BoneMassKg)
	add("visceral_fat", float64(oldest.VisceralFat), float64(latest.VisceralFat))
	add("bmr", float64(oldest.BMR), float64(latest.BMR))
	add("metabolic_age", float64(oldest.MetabolicAge), float64(latest.MetabolicAge))
	oldFat, oldFatOK := derivedMass(oldest.WeightKg, oldest.BodyFatPct)
	newFat, newFatOK := derivedMass(latest.WeightKg, latest.BodyFatPct)
	if oldFatOK && newFatOK {
		out["fat_mass_kg"] = roundTool1(newFat - oldFat)
	}
	oldMuscle, oldMuscleOK := derivedMass(oldest.WeightKg, oldest.MusclePct)
	newMuscle, newMuscleOK := derivedMass(latest.WeightKg, latest.MusclePct)
	if oldMuscleOK && newMuscleOK {
		out["muscle_mass_kg"] = roundTool1(newMuscle - oldMuscle)
	}
	oldWater, oldWaterOK := derivedMass(oldest.WeightKg, oldest.WaterPct)
	newWater, newWaterOK := derivedMass(latest.WeightKg, latest.WaterPct)
	if oldWaterOK && newWaterOK {
		out["body_water_kg"] = roundTool1(newWater - oldWater)
	}
	return out
}

func bodyAverage(rows []zepp.Body, value func(zepp.Body) float64) (float64, bool) {
	var sum float64
	var count int
	for _, row := range rows {
		v := value(row)
		if v > 0 {
			sum += v
			count++
		}
	}
	if count == 0 {
		return 0, false
	}
	return sum / float64(count), true
}

func derivedMass(weight, percent float64) (float64, bool) {
	if weight <= 0 || percent <= 0 {
		return 0, false
	}
	return roundTool1(weight * percent / 100), true
}

func roundTool1(v float64) float64 { return math.Round(v*10) / 10 }
