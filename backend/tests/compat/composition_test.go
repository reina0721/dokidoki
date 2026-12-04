package compat_test

import (
	"context"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

func TestFullSelectionPreflightsBeforeConfiguration(t *testing.T) {
	catalog := serverfull.Catalog()
	catalog.Profile.Selected = append(catalog.Profile.Selected, "fixture.missing")
	loads := 0
	install := catalog.NewBindings
	catalog.NewBindings = func(current *assemble.Catalog) {
		install(current)
		for id := range current.SectionLoaders {
			current.SectionLoaders[id] = func(context.Context, config.Section) (assemble.Register, error) { loads++; return nil, nil }
		}
	}
	_, err := assemble.Build(t.Context(), catalog, func(context.Context, []string) (map[string]string, error) { loads++; return nil, nil })
	if err == nil || !strings.Contains(err.Error(), "fixture.missing") || !strings.Contains(err.Error(), "serverfull") || loads != 0 {
		t.Fatalf("missing unit must name its profile before loading settings: %v, loads=%d", err, loads)
	}
}

func BenchmarkFullComposition(b *testing.B) {
	b.Setenv("SERVER_TLS_MODE", "proxy")
	b.Setenv("DATABASE_URI", "mongodb://127.0.0.1:1")
	b.Setenv("DATABASE_NAME", "composition_fixture")
	b.Run("serverfull", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			plan, err := assemble.Build(b.Context(), serverfull.Catalog(), nil)
			if err != nil {
				b.Fatal(err)
			}
			if _, err = host.New(plan, host.Options{}); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("static-preflight", func(b *testing.B) {
		catalog := serverfull.Catalog()
		b.ReportAllocs()
		for b.Loop() {
			if _, err := assemble.Resolve(catalog.Profile, catalog.Manifests); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func TestInvalidLoggingPreventsSiteConstruction(t *testing.T) {
	t.Setenv("SERVER_TLS_MODE", "proxy")
	t.Setenv("DATABASE_URI", "mongodb://127.0.0.1:1")
	t.Setenv("DATABASE_NAME", "composition_fixture")
	t.Setenv("LOG_LEVEL", "unexpected-level")
	plan, err := assemble.Build(t.Context(), serverfull.Catalog(), nil)
	if err == nil || !strings.Contains(err.Error(), "system.telemetry.logger") || len(plan.Units) != 0 {
		t.Fatalf("invalid logging produced a startable site or lost the owner: %v, units=%d", err, len(plan.Units))
	}
}

// Composition validates and binds the real full profile without listening or connecting.
func BenchmarkProductComposition(b *testing.B) {
	load := fixtureConfig("mongodb://127.0.0.1:1/", "unopened")
	b.ReportAllocs()
	for b.Loop() {
		plan, err := assemble.Build(b.Context(), serverfull.Catalog(), load)
		if err != nil {
			b.Fatal(err)
		}
		if _, err = host.New(plan, host.Options{}); err != nil {
			b.Fatal(err)
		}
	}
}
