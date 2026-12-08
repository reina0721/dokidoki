package compat_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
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

func TestFullProfileRejectsMissingOrIncompatiblePermissionProviderBeforeIO(t *testing.T) {
	cloneManifests := func(src []spi.Manifest) []spi.Manifest {
		out := make([]spi.Manifest, len(src))
		for i, m := range src {
			m.Units = slices.Clone(m.Units)
			for j, u := range m.Units {
				u.Provides = slices.Clone(u.Provides)
				u.Contributes = slices.Clone(u.Contributes)
				m.Units[j] = u
			}
			out[i] = m
		}
		return out
	}
	assertPreflightRejectsBeforeIO := func(t *testing.T, mutate func(*assemble.Catalog), wantSubstr string) {
		t.Helper()
		catalog := serverfull.Catalog()
		catalog.Profile.Selected = slices.Clone(catalog.Profile.Selected)
		catalog.Manifests = cloneManifests(catalog.Manifests)
		mutate(&catalog)
		loads := 0
		install := catalog.NewBindings
		catalog.NewBindings = func(current *assemble.Catalog) {
			install(current)
			for id := range current.SectionLoaders {
				current.SectionLoaders[id] = func(context.Context, config.Section) (assemble.Register, error) { loads++; return nil, nil }
			}
			for id := range current.Loaders {
				current.Loaders[id] = func(context.Context) (assemble.Register, error) { loads++; return nil, nil }
			}
		}
		_, err := assemble.Build(t.Context(), catalog, func(context.Context, []string) (map[string]string, error) { loads++; return nil, nil })
		if err == nil || !strings.Contains(err.Error(), wantSubstr) || loads != 0 {
			t.Fatalf("preflight error=%v (want %q), loads=%d", err, wantSubstr, loads)
		}
	}

	t.Run("missing-permission-provider", func(t *testing.T) {
		assertPreflightRejectsBeforeIO(t, func(c *assemble.Catalog) {
			c.Profile.Selected = slices.DeleteFunc(c.Profile.Selected, func(id string) bool { return id == "domains.rbac.path" })
		}, "rbac.path")
	})
	t.Run("incompatible-permission-provider-major", func(t *testing.T) {
		assertPreflightRejectsBeforeIO(t, func(c *assemble.Catalog) {
			for i := range c.Manifests {
				for j := range c.Manifests[i].Units {
					if c.Manifests[i].Units[j].ID == "domains.rbac.path" {
						for k := range c.Manifests[i].Units[j].Provides {
							if c.Manifests[i].Units[j].Provides[k].Name == "rbac.path" {
								c.Manifests[i].Units[j].Provides[k].Version = spi.Version{Major: 2}
							}
						}
					}
				}
			}
		}, "rbac.path")
	})
	t.Run("missing-permission-slot-contribution", func(t *testing.T) {
		assertPreflightRejectsBeforeIO(t, func(c *assemble.Catalog) {
			c.Profile.Selected = slices.DeleteFunc(c.Profile.Selected, func(id string) bool { return id == "domains.rbac.path-proof" })
		}, "sessionguard.permission-check")
	})
	t.Run("incompatible-permission-slot-major", func(t *testing.T) {
		assertPreflightRejectsBeforeIO(t, func(c *assemble.Catalog) {
			for i := range c.Manifests {
				for j := range c.Manifests[i].Units {
					if c.Manifests[i].Units[j].ID == "domains.rbac.path-proof" {
						for k := range c.Manifests[i].Units[j].Contributes {
							if c.Manifests[i].Units[j].Contributes[k].Slot == "sessionguard.permission-check" {
								c.Manifests[i].Units[j].Contributes[k].Major = 2
							}
						}
					}
				}
			}
		}, "sessionguard.permission-check")
	})
	t.Run("missing-storage-readiness-provider", func(t *testing.T) {
		assertPreflightRejectsBeforeIO(t, func(c *assemble.Catalog) {
			c.Profile.Selected = slices.DeleteFunc(c.Profile.Selected, func(id string) bool { return id == "system.storage.readiness" })
		}, "storage.write-readiness")
	})
}

func BenchmarkFullComposition(b *testing.B) {
	b.Setenv("DATA_DIR", b.TempDir())
	b.Setenv("SERVER_TLS_MODE", "proxy")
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
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("SERVER_TLS_MODE", "proxy")
	t.Setenv("LOG_LEVEL", "unexpected-level")
	plan, err := assemble.Build(t.Context(), serverfull.Catalog(), nil)
	if err == nil || !strings.Contains(err.Error(), "system.telemetry.logger") || len(plan.Units) != 0 {
		t.Fatalf("invalid logging produced a startable site or lost the owner: %v, units=%d", err, len(plan.Units))
	}
}

// Composition validates and binds the real full profile without listening or connecting.
func BenchmarkProductComposition(b *testing.B) {
	dataDir := b.TempDir()
	load := func(_ context.Context, keys []string) (map[string]string, error) {
		out := map[string]string{}
		for _, k := range keys {
			switch k {
			case "DATA_DIR":
				out[k] = dataDir
			case "SERVER_TLS_MODE":
				out[k] = "proxy"
			}
		}
		return out, nil
	}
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
