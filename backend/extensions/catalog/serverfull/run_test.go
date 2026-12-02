package serverfull

import (
	"context"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
)

func TestFullStartupUsesConfiguredPreparationWindow(t *testing.T) {
	for _, tc := range []struct {
		setting string
		want    time.Duration
	}{{"", 39 * time.Second}, {"600ms", 16800 * time.Millisecond}} {
		plan, err := assemble.Build(t.Context(), Catalog(), func(context.Context, []string) (map[string]string, error) {
			return map[string]string{"MONGODB_URI": "mongodb://127.0.0.1:1", "MONGODB_NAME": "test", "MONGODB_TIMEOUT": tc.setting, "SERVER_TLS_MODE": "proxy"}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if got := startupTimeout(plan); got != tc.want {
			t.Errorf("MONGODB_TIMEOUT=%q gave startup window %v, want %v", tc.setting, got, tc.want)
		}
	}
}
