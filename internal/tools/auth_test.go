package tools

import (
	"context"
	"testing"

	"github.com/kondratjev/zepp-mcp-go/internal/api"
)

func TestProfileName(t *testing.T) {
	tests := []struct {
		name     string
		ctx      context.Context
		explicit string
		want     string
	}{
		{name: "explicit", ctx: api.WithUser(context.Background(), "ctx"), explicit: "work", want: "work"},
		{name: "context user", ctx: api.WithUser(context.Background(), "alice"), want: "alice"},
		{name: "default", ctx: context.Background(), want: "default"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := profileName(tt.ctx, tt.explicit); got != tt.want {
				t.Fatalf("profileName() = %q, want %q", got, tt.want)
			}
		})
	}
}
