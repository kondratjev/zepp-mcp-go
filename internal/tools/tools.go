package tools

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kondratjev/zepp-mcp-go/internal/api"
	"github.com/kondratjev/zepp-mcp-go/internal/zepp"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerAuth(s *api.Server) {
	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "check_auth_status", Description: "Read-only. Report the saved Zepp apptoken, profile, region and cache state without network access.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, any, error) {
		return api.ToolResult(s.AuthStatus(ctx))
	})
	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "setup_credentials", Description: "Save a Zepp apptoken and validate it. The apptoken comes from the apptoken cookie on user.huami.com.", Annotations: writeNonIdempotent()}, func(ctx context.Context, _ *mcp.CallToolRequest, in api.SetupInput) (*mcp.CallToolResult, any, error) {
		p, err := s.Setup(ctx, in)
		if err != nil {
			return api.ErrorResult("setup_failed", err.Error(), "Copy the apptoken cookie from https://user.huami.com/privacy2/index.html after signing in.")
		}
		return api.ToolResult(map[string]any{"profile": profileName(ctx, in.Profile), "user_id": p.UserID, "region": p.Region, "timezone": p.Timezone, "config_path": s.ConfigPath()})
	})
	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_profile", Description: "Read-only. Return the Zepp user id, region, timezone and available data counts.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, any, error) {
		snap, err := s.Snapshot(ctx, false)
		if err != nil {
			return snapshotError(err)
		}
		return api.ToolResult(map[string]any{"user_id": snap.UserID, "region": profileRegion(s), "days": snap.Days, "fetched_at": snap.FetchedAt, "counts": counts(snap)})
	})
}

func registerHealth(s *api.Server) {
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

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "list_workouts", Description: "Read-only. Workout history with type, duration, distance, calories and heart rate.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in workoutInput) (*mcp.CallToolResult, any, error) {
		snap, from, to, err := loadWindow(ctx, s, in.Since, in.Until, 90)
		if err != nil {
			return snapshotError(err)
		}
		var rows []zepp.Workout
		for _, x := range snap.Workouts {
			date := x.StartAt.Format("2006-01-02")
			if inRange(date, from, to) {
				rows = append(rows, x)
			}
		}
		total := len(rows)
		rows = page(rows, in.Limit, in.Offset, 100)
		return api.ToolResult(map[string]any{"since": from, "until": to, "workouts": rows, "count": len(rows), "total": total})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_workout_detail", Description: "Read-only. Raw Zepp detail for one workout track id (GPS, heart-rate and pace series when available).", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in detailInput) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(in.TrackID) == "" {
			return api.ErrorResult("track_required", "track_id is required", "Use list_workouts to get a track id.")
		}
		detail, err := s.WorkoutDetail(ctx, in.TrackID, strings.TrimSpace(in.Source))
		if err != nil {
			return api.ErrorResult("detail_failed", err.Error(), "Check that the workout belongs to this account.")
		}
		return api.ToolResult(detail)
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_workout_analytics", Description: "Read-only. Per-split pace, heart rate and elevation plus time in heart-rate zones for one workout. Zones use percentages of the workout max heart rate.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in trackInput) (*mcp.CallToolResult, any, error) {
		trackID := strings.TrimSpace(in.TrackID)
		if trackID == "" {
			return api.ErrorResult("track_required", "track_id is required", "Use list_workouts to get a track id.")
		}
		split := in.SplitMeters
		if split <= 0 {
			split = 1000
		}
		if split < 100 {
			split = 100
		}
		if split > 10000 {
			split = 10000
		}
		analytics, err := s.WorkoutAnalytics(ctx, trackID, strings.TrimSpace(in.Source), split)
		if err != nil {
			return api.ErrorResult("analytics_failed", err.Error(), "Check that the workout belongs to this account and has time or distance data.")
		}
		return api.ToolResult(analytics)
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "list_devices", Description: "Read-only. Bound Zepp devices with model, firmware, serial and active state. Device auth keys are never returned.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, any, error) {
		rows, err := s.Devices(ctx)
		if err != nil {
			return api.ErrorResult("devices_failed", err.Error(), "The apptoken may be expired; run setup_credentials with a fresh token.")
		}
		return api.ToolResult(map[string]any{"devices": rows, "count": len(rows)})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_workout_track", Description: "Read-only. Decoded GPS, altitude, heart-rate, cadence and power points for one workout.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in trackInput) (*mcp.CallToolResult, any, error) {
		trackID := strings.TrimSpace(in.TrackID)
		if trackID == "" {
			return api.ErrorResult("track_required", "track_id is required", "Use list_workouts to get a track id.")
		}
		track, err := s.WorkoutTrack(ctx, trackID, strings.TrimSpace(in.Source))
		if err != nil {
			return api.ErrorResult("track_failed", err.Error(), "Check that the workout belongs to this account.")
		}
		total := len(track.Points)
		limit := in.Limit
		if limit <= 0 {
			limit = 10000
		}
		track.Points = page(track.Points, limit, in.Offset, 10000)
		return api.ToolResult(map[string]any{"track_id": track.TrackID, "source": track.Source, "start_at": track.StartAt, "has_gps": track.HasGPS, "distance_m": track.Distance, "points": track.Points, "count": len(track.Points), "total": total})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "export_workout_gpx", Description: "Read-only. Export one workout with a GPS track as GPX 1.1 text.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in trackInput) (*mcp.CallToolResult, any, error) {
		trackID := strings.TrimSpace(in.TrackID)
		if trackID == "" {
			return api.ErrorResult("track_required", "track_id is required", "Use list_workouts to get a track id.")
		}
		track, err := s.WorkoutTrack(ctx, trackID, strings.TrimSpace(in.Source))
		if err != nil {
			return api.ErrorResult("track_failed", err.Error(), "Check that the workout belongs to this account.")
		}
		content, err := track.GPX()
		if err != nil {
			return api.ErrorResult("gpx_unavailable", err.Error(), "Indoor workouts usually have no GPS track.")
		}
		return api.ToolResult(map[string]any{"track_id": track.TrackID, "format": "gpx", "point_count": len(track.Points), "content": content})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_stress", Description: "Read-only. Daily stress from HRV with avg/max/min, zone percentages and 5-minute readings.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in deepInput) (*mcp.CallToolResult, any, error) {
		from, to, err := parseWindow(in.Since, in.Until, 30, time.Now())
		if err != nil {
			return api.ErrorResult("invalid_time", err.Error(), "Pass RFC3339 timestamps or dates.")
		}
		rows, err := s.Stress(ctx, from, to)
		if err != nil {
			return api.ErrorResult("stress_failed", err.Error(), "Stress needs HRV data and a valid apptoken.")
		}
		total := len(rows)
		rows = page(rows, in.Limit, in.Offset, 500)
		return api.ToolResult(map[string]any{"since": from, "until": to, "stress": rows, "count": len(rows), "total": total})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_training_load", Description: "Read-only. Zepp exertion: exercise score, target, completion, recovery and ATL/CTL/TSB.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in deepInput) (*mcp.CallToolResult, any, error) {
		from, to, err := parseWindow(in.Since, in.Until, 90, time.Now())
		if err != nil {
			return api.ErrorResult("invalid_time", err.Error(), "Pass RFC3339 timestamps or dates.")
		}
		rows, err := s.TrainingLoad(ctx, from, to)
		if err != nil {
			return api.ErrorResult("training_load_failed", err.Error(), "Training load may be unavailable for this device.")
		}
		total := len(rows)
		rows = page(rows, in.Limit, in.Offset, 500)
		return api.ToolResult(map[string]any{"since": from, "until": to, "training_load": rows, "count": len(rows), "total": total})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_sport_load", Description: "Read-only. Daily and weekly Zepp training load with the optimal range and overreaching flag.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in deepInput) (*mcp.CallToolResult, any, error) {
		from, to, err := parseWindow(in.Since, in.Until, 90, time.Now())
		if err != nil {
			return api.ErrorResult("invalid_time", err.Error(), "Pass RFC3339 timestamps or dates.")
		}
		rows, err := s.SportLoad(ctx, from, to)
		if err != nil {
			return api.ErrorResult("sport_load_failed", err.Error(), "Sport load may be unavailable for this device.")
		}
		total := len(rows)
		rows = page(rows, in.Limit, in.Offset, 500)
		return api.ToolResult(map[string]any{"since": from, "until": to, "sport_load": rows, "count": len(rows), "total": total})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_vo2_max", Description: "Read-only. Zepp VO2 max estimates from qualifying outdoor workouts.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in deepInput) (*mcp.CallToolResult, any, error) {
		from, to, err := parseWindow(in.Since, in.Until, 365, time.Now())
		if err != nil {
			return api.ErrorResult("invalid_time", err.Error(), "Pass RFC3339 timestamps or dates.")
		}
		rows, err := s.VO2Max(ctx, from, to)
		if err != nil {
			return api.ErrorResult("vo2max_failed", err.Error(), "VO2 max needs qualifying outdoor workouts.")
		}
		total := len(rows)
		rows = page(rows, in.Limit, in.Offset, 500)
		return api.ToolResult(map[string]any{"since": from, "until": to, "vo2_max": rows, "count": len(rows), "total": total})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_readiness", Description: "Read-only. Zepp readiness score with HRV, resting-HR, skin-temperature, sleep-breathing, physical and mental component scores.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in deepInput) (*mcp.CallToolResult, any, error) {
		from, to, err := parseWindow(in.Since, in.Until, 30, time.Now())
		if err != nil {
			return api.ErrorResult("invalid_time", err.Error(), "Pass RFC3339 timestamps or dates.")
		}
		rows, err := s.Readiness(ctx, from, to)
		if err != nil {
			return api.ErrorResult("readiness_failed", err.Error(), "Readiness needs a device with overnight recovery scoring.")
		}
		total := len(rows)
		rows = page(rows, in.Limit, in.Offset, 500)
		return api.ToolResult(map[string]any{"since": from, "until": to, "readiness": rows, "count": len(rows), "total": total, "note": "skin_temperature_offset_raw_unverified is the raw readiness field; its unit is not confirmed."})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_hrv", Description: "Read-only. Daily HRV averages with minute-level RMSSD and SDNN samples; SDNN unit is unverified.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in deepInput) (*mcp.CallToolResult, any, error) {
		from, to, err := parseWindow(in.Since, in.Until, 30, time.Now())
		if err != nil {
			return api.ErrorResult("invalid_time", err.Error(), "Pass RFC3339 timestamps or dates.")
		}
		rows, err := s.HRV(ctx, from, to)
		if err != nil {
			return api.ErrorResult("hrv_failed", err.Error(), "HRV needs overnight heart-rate data.")
		}
		total := len(rows)
		rows = page(rows, in.Limit, in.Offset, 500)
		return api.ToolResult(map[string]any{"since": from, "until": to, "hrv": rows, "count": len(rows), "total": total})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_respiratory_rate", Description: "Read-only. Daily respiratory rate from overnight per-minute samples.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in deepInput) (*mcp.CallToolResult, any, error) {
		from, to, err := parseWindow(in.Since, in.Until, 30, time.Now())
		if err != nil {
			return api.ErrorResult("invalid_time", err.Error(), "Pass RFC3339 timestamps or dates.")
		}
		rows, err := s.RespiratoryRate(ctx, from, to)
		if err != nil {
			return api.ErrorResult("respiratory_failed", err.Error(), "Respiratory rate needs overnight sensor data.")
		}
		total := len(rows)
		rows = page(rows, in.Limit, in.Offset, 500)
		return api.ToolResult(map[string]any{"since": from, "until": to, "respiratory_rate": rows, "count": len(rows), "total": total})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_body_charge", Description: "Read-only. Zepp Body Charge daily min/max/average with mental and physical components.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in deepInput) (*mcp.CallToolResult, any, error) {
		from, to, err := parseWindow(in.Since, in.Until, 30, time.Now())
		if err != nil {
			return api.ErrorResult("invalid_time", err.Error(), "Pass RFC3339 timestamps or dates.")
		}
		rows, err := s.BodyCharge(ctx, from, to)
		if err != nil {
			return api.ErrorResult("body_charge_failed", err.Error(), "Body Charge may be unavailable for this account or device.")
		}
		total := len(rows)
		rows = page(rows, in.Limit, in.Offset, 500)
		return api.ToolResult(map[string]any{"since": from, "until": to, "body_charge": rows, "count": len(rows), "total": total, "note": "mental_avg_unverified and physical_avg_unverified use raw component values."})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_sleep_breathing", Description: "Read-only. Overnight ODI, desaturation events, measured minutes and sleep-breathing score.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in deepInput) (*mcp.CallToolResult, any, error) {
		from, to, err := parseWindow(in.Since, in.Until, 30, time.Now())
		if err != nil {
			return api.ErrorResult("invalid_time", err.Error(), "Pass RFC3339 timestamps or dates.")
		}
		rows, err := s.SleepBreathing(ctx, from, to)
		if err != nil {
			return api.ErrorResult("sleep_breathing_failed", err.Error(), "Overnight SpO2 needs a compatible device.")
		}
		total := len(rows)
		rows = page(rows, in.Limit, in.Offset, 500)
		return api.ToolResult(map[string]any{"since": from, "until": to, "nights": rows, "count": len(rows), "total": total, "note": "Not a medical diagnosis; ODI is computed from overnight oxygen desaturation events."})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_daily_health", Description: "Read-only. Daily steps, active calories, active minutes and distances with Zepp goals and goal-met flags.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in deepInput) (*mcp.CallToolResult, any, error) {
		from, to, err := parseWindow(in.Since, in.Until, 30, time.Now())
		if err != nil {
			return api.ErrorResult("invalid_time", err.Error(), "Pass RFC3339 timestamps or dates.")
		}
		rows, err := s.DailyHealth(ctx, from, to)
		if err != nil {
			return api.ErrorResult("daily_health_failed", err.Error(), "Daily health goals need a device that records activity goals.")
		}
		total := len(rows)
		rows = page(rows, in.Limit, in.Offset, 500)
		return api.ToolResult(map[string]any{"since": from, "until": to, "daily_health": rows, "count": len(rows), "total": total})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_spo2", Description: "Read-only. Manual SpO2 readings and oxygen-desaturation events from the blood-oxygen event stream; use get_sleep_breathing for overnight ODI.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in deepInput) (*mcp.CallToolResult, any, error) {
		from, to, err := parseWindow(in.Since, in.Until, 14, time.Now())
		if err != nil {
			return api.ErrorResult("invalid_time", err.Error(), "Pass RFC3339 timestamps or dates.")
		}
		rows, err := s.SpO2(ctx, from, to)
		if err != nil {
			return api.ErrorResult("spo2_failed", err.Error(), "SpO2 needs a device with a pulse oximeter.")
		}
		total := len(rows)
		rows = page(rows, in.Limit, in.Offset, 1000)
		return api.ToolResult(map[string]any{"since": from, "until": to, "spo2": rows, "count": len(rows), "total": total})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_pai", Description: "Read-only. PAI daily score, rolling total, zone scores/minutes and PAI heart rates.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in deepInput) (*mcp.CallToolResult, any, error) {
		from, to, err := parseWindow(in.Since, in.Until, 30, time.Now())
		if err != nil {
			return api.ErrorResult("invalid_time", err.Error(), "Pass RFC3339 timestamps or dates.")
		}
		rows, err := s.PAI(ctx, from, to)
		if err != nil {
			return api.ErrorResult("pai_failed", err.Error(), "PAI may be unavailable for this account or device.")
		}
		total := len(rows)
		rows = page(rows, in.Limit, in.Offset, 1000)
		return api.ToolResult(map[string]any{"since": from, "until": to, "pai": rows, "count": len(rows), "total": total})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_skin_temperature", Description: "Read-only. Overnight skin-temperature deviation from the personal baseline, score and baseline.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in deepInput) (*mcp.CallToolResult, any, error) {
		from, to, err := parseWindow(in.Since, in.Until, 14, time.Now())
		if err != nil {
			return api.ErrorResult("invalid_time", err.Error(), "Pass RFC3339 timestamps or dates.")
		}
		rows, err := s.SkinTemperature(ctx, from, to)
		if err != nil {
			return api.ErrorResult("temperature_failed", err.Error(), "Skin temperature needs overnight readiness data.")
		}
		total := len(rows)
		rows = page(rows, in.Limit, in.Offset, 1000)
		return api.ToolResult(map[string]any{"since": from, "until": to, "temperature": rows, "count": len(rows), "total": total, "note": "delta_c is a calibrated deviation from the personal baseline, not absolute body temperature."})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_health_events", Description: "Read-only. Generic Zepp event stream for respiratory rate, HRV, body battery and other event types.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in eventInput) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(in.EventType) == "" {
			return api.ErrorResult("event_required", "event_type is required", "For example RespiratoryRate with sub_type real_data.")
		}
		from, to, err := parseWindow(in.Since, in.Until, 7, time.Now())
		if err != nil {
			return api.ErrorResult("invalid_time", err.Error(), "Pass RFC3339 timestamps or dates.")
		}
		rows, err := s.HealthEvents(ctx, strings.TrimSpace(in.EventType), strings.TrimSpace(in.SubType), from, to, in.Version, in.Limit)
		if err != nil {
			return api.ErrorResult("events_failed", err.Error(), "Check event_type/sub_type and whether the device records them.")
		}
		total := len(rows)
		rows = page(rows, in.Limit, in.Offset, 1000)
		return api.ToolResult(map[string]any{"event_type": in.EventType, "sub_type": in.SubType, "since": from, "until": to, "items": rows, "count": len(rows), "total": total})
	})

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

func registerAnalytics(s *api.Server) {
	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_trend", Description: "Read-only. Weekly trend and weekly slope for steps, distance, calories, sleep, resting heart rate, weight or body composition.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in trendInput) (*mcp.CallToolResult, any, error) {
		if !zepp.Metrics[in.Metric] {
			names := make([]string, 0, len(zepp.Metrics))
			for name := range zepp.Metrics {
				names = append(names, name)
			}
			sort.Strings(names)
			return api.ErrorResult("invalid_metric", "unknown metric "+in.Metric, "Use one of: "+strings.Join(names, ", "))
		}
		snap, from, to, err := loadWindow(ctx, s, in.Since, in.Until, 90)
		if err != nil {
			return snapshotError(err)
		}
		filtered := filterSnapshot(snap, from, to)
		trend, err := zepp.BuildTrend(filtered, in.Metric)
		if err != nil {
			return api.ErrorResult("trend_failed", err.Error(), "")
		}
		return api.ToolResult(map[string]any{"since": from, "until": to, "trend": trend})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_recovery_trend", Description: "Read-only. Weekly trends for readiness, HRV, respiratory rate and Body Charge. Metric is readiness_score, hrv_rmssd_ms, hrv_sdnn_ms, respiratory_rate, body_charge or all.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in recoveryInput) (*mcp.CallToolResult, any, error) {
		metric := strings.TrimSpace(in.Metric)
		if metric == "" {
			metric = "all"
		}
		names := recoveryMetricNames
		if metric != "all" {
			if !validRecoveryMetric(metric) {
				return api.ErrorResult("invalid_metric", "unknown recovery metric "+metric, "Use readiness_score, hrv_rmssd_ms, hrv_sdnn_ms, respiratory_rate, body_charge or all.")
			}
			names = []string{metric}
		}
		from, to, err := parseWindow(in.Since, in.Until, 30, time.Now())
		if err != nil {
			return api.ErrorResult("invalid_time", err.Error(), "Pass RFC3339 timestamps or dates.")
		}
		trends := map[string]zepp.Trend{}
		failures := map[string]string{}
		total := 0
		for _, name := range names {
			samples, err := recoverySamples(ctx, s, name, from, to)
			if err != nil {
				failures[name] = err.Error()
				continue
			}
			trends[name] = zepp.BuildTrendSamples(name, samples)
			total += len(samples)
		}
		if len(trends) == 0 {
			return api.ErrorResult("recovery_failed", "no recovery metric could be read", "Check the apptoken, region and whether the device records readiness, HRV or Body Charge.")
		}
		result := map[string]any{"since": from, "until": to, "metric": metric, "trends": trends, "count": total}
		if len(failures) > 0 {
			result["errors"] = failures
		}
		return api.ToolResult(result)
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "compare_periods", Description: "Read-only. Compare average daily metrics between two date ranges.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in compareInput) (*mcp.CallToolResult, any, error) {
		from1, to1, err := parseRange(in.From1, in.To1)
		if err != nil {
			return api.ErrorResult("invalid_time", err.Error(), "Use RFC3339 timestamps or YYYY-MM-DD dates.")
		}
		from2, to2, err := parseRange(in.From2, in.To2)
		if err != nil {
			return api.ErrorResult("invalid_time", err.Error(), "Use RFC3339 timestamps or YYYY-MM-DD dates.")
		}
		snap, err := s.Snapshot(ctx, false)
		if err != nil {
			return snapshotError(err)
		}
		return api.ToolResult(zepp.ComparePeriods(*snap, from1, to1, from2, to2))
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "refresh_sync", Description: "Read-only. Bypass the five-minute cache and download a fresh Zepp snapshot.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, any, error) {
		snap, err := s.Refresh(ctx)
		if err != nil {
			return snapshotError(err)
		}
		return api.ToolResult(map[string]any{"synced_at": snap.FetchedAt, "user_id": snap.UserID, "days": snap.Days, "counts": counts(snap)})
	})

	mcp.AddTool(s.MCP(), &mcp.Tool{Name: "get_raw_collection", Description: "Read-only. Redacted raw Zepp payloads for band, heart_rate, workouts or body.", Annotations: readOnly()}, func(ctx context.Context, _ *mcp.CallToolRequest, in rawInput) (*mcp.CallToolResult, any, error) {
		snap, err := s.Snapshot(ctx, false)
		if err != nil {
			return snapshotError(err)
		}
		value, ok := snap.Raw[in.Collection]
		if !ok {
			keys := make([]string, 0, len(snap.Raw))
			for k := range snap.Raw {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			return api.ErrorResult("unknown_collection", "unknown collection "+in.Collection, "Use one of: "+strings.Join(keys, ", "))
		}
		arr, isArray := value.([]any)
		if !isArray {
			return api.ToolResult(map[string]any{"collection": in.Collection, "data": value})
		}
		limit := in.Limit
		if limit <= 0 {
			limit = 50
		}
		if limit > 1000 {
			limit = 1000
		}
		offset := in.Offset
		if offset < 0 {
			offset = 0
		}
		start := offset
		if start > len(arr) {
			start = len(arr)
		}
		end := start + limit
		if end > len(arr) {
			end = len(arr)
		}
		return api.ToolResult(map[string]any{"collection": in.Collection, "rows": arr[start:end], "count": end - start, "total": len(arr)})
	})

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

type windowInput struct {
	Since string `json:"since,omitempty"`
	Until string `json:"until,omitempty"`
}

type heartInput struct {
	windowInput
	Limit  int `json:"limit,omitempty"`
	Offset int `json:"offset,omitempty"`
}

type workoutInput struct {
	windowInput
	Limit  int `json:"limit,omitempty"`
	Offset int `json:"offset,omitempty"`
}

type detailInput struct {
	TrackID string `json:"track_id"`
	Source  string `json:"source,omitempty"`
}

type trackInput struct {
	TrackID     string  `json:"track_id"`
	Source      string  `json:"source,omitempty"`
	SplitMeters float64 `json:"split_meters,omitempty"`
	Limit       int     `json:"limit,omitempty"`
	Offset      int     `json:"offset,omitempty"`
}

type deepInput struct {
	windowInput
	Limit  int `json:"limit,omitempty"`
	Offset int `json:"offset,omitempty"`
}

type eventInput struct {
	windowInput
	EventType string `json:"event_type"`
	SubType   string `json:"sub_type,omitempty"`
	Version   string `json:"version,omitempty"`
	Limit     int    `json:"limit,omitempty"`
	Offset    int    `json:"offset,omitempty"`
}

type trendInput struct {
	windowInput
	Metric string `json:"metric,omitempty"`
}

type recoveryInput struct {
	windowInput
	Metric string `json:"metric,omitempty"`
}

var recoveryMetricNames = []string{"readiness_score", "hrv_rmssd_ms", "hrv_sdnn_ms", "respiratory_rate", "body_charge"}

type compareInput struct {
	From1 string `json:"from1"`
	To1   string `json:"to1"`
	From2 string `json:"from2"`
	To2   string `json:"to2"`
}

type rawInput struct {
	Collection string `json:"collection"`
	Limit      int    `json:"limit,omitempty"`
	Offset     int    `json:"offset,omitempty"`
}

type exportInput struct {
	Dataset string `json:"dataset"`
	Format  string `json:"format,omitempty"`
	Since   string `json:"since,omitempty"`
	Until   string `json:"until,omitempty"`
	Limit   int    `json:"limit,omitempty"`
}

func loadWindow(ctx context.Context, s *api.Server, since, until string, defaultDays int) (*zepp.Snapshot, string, string, error) {
	from, to, err := parseWindow(since, until, defaultDays, time.Now())
	if err != nil {
		return nil, "", "", err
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

func validRecoveryMetric(metric string) bool {
	for _, name := range recoveryMetricNames {
		if name == metric {
			return true
		}
	}
	return false
}

func recoverySamples(ctx context.Context, s *api.Server, metric, from, to string) ([]zepp.Sample, error) {
	var samples []zepp.Sample
	switch metric {
	case "readiness_score":
		rows, err := s.Readiness(ctx, from, to)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.Score != nil && inRange(row.Date, from, to) {
				samples = append(samples, zepp.Sample{Date: row.Date, Value: float64(*row.Score)})
			}
		}
	case "hrv_rmssd_ms":
		rows, err := s.HRV(ctx, from, to)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.RMSSDAvg != nil && inRange(row.Date, from, to) {
				samples = append(samples, zepp.Sample{Date: row.Date, Value: *row.RMSSDAvg})
			}
		}
	case "hrv_sdnn_ms":
		rows, err := s.HRV(ctx, from, to)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.SDNNAvg != nil && inRange(row.Date, from, to) {
				samples = append(samples, zepp.Sample{Date: row.Date, Value: *row.SDNNAvg})
			}
		}
	case "respiratory_rate":
		rows, err := s.RespiratoryRate(ctx, from, to)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.Avg != nil && inRange(row.Date, from, to) {
				samples = append(samples, zepp.Sample{Date: row.Date, Value: *row.Avg})
			}
		}
	case "body_charge":
		rows, err := s.BodyCharge(ctx, from, to)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.Avg != nil && inRange(row.Date, from, to) {
				samples = append(samples, zepp.Sample{Date: row.Date, Value: *row.Avg})
			}
		}
	default:
		return nil, fmt.Errorf("unknown recovery metric %q", metric)
	}
	return samples, nil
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
	code, hint := "sync_failed", "Call setup_credentials with an apptoken copied from user.huami.com."
	if strings.Contains(strings.ToLower(err.Error()), "unknown profile") {
		code = "unknown_profile"
	}
	return api.ErrorResult(code, err.Error(), hint)
}

func profileName(ctx context.Context, explicit string) string {
	if explicit != "" {
		return explicit
	}
	if v := api.UserID(ctx); v != "" {
		return v
	}
	return "default"
}

func profileRegion(s *api.Server) string {
	return s.Region()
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
