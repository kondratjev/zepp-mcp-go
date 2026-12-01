package tools

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/kondratjev/zepp-mcp-go/internal/api"
	"github.com/kondratjev/zepp-mcp-go/internal/zepp"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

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
