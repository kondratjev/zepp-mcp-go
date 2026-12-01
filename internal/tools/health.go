package tools

import (
	"context"
	"strings"
	"time"

	"github.com/kondratjev/zepp-mcp-go/internal/api"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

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

func registerHealth(s *api.Server) {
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

}
