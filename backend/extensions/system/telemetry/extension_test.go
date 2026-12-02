package telemetry

import (
	"context"
	"log/slog"
	"testing"
)

type section string

func (v section) Lookup(key string) (string, bool) { return string(v), key == "LOG_LEVEL" }
func TestRegisteredLoggersAreIndependent(t *testing.T) {
	lvl, err := Load(t.Context(), section("warn"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := Register(lvl)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Register(slog.LevelDebug)
	if err != nil {
		t.Fatal(err)
	}
	if a == b || a.Enabled(context.Background(), slog.LevelInfo) || !b.Enabled(context.Background(), slog.LevelInfo) {
		t.Fatal("instance level leaked")
	}
}
