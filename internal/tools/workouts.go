package tools

import (
	"context"
	"strings"

	"github.com/kondratjev/zepp-mcp-go/internal/api"
	"github.com/kondratjev/zepp-mcp-go/internal/zepp"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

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

func registerWorkoutHistory(s *api.Server) {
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
}

func registerWorkoutTracks(s *api.Server) {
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
}
