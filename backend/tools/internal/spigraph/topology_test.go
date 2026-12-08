package spigraph

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
)

func syntheticTopology(t *testing.T) *Topology {
	t.Helper()
	ver1 := spi.Version{Major: 1, Minor: 0}
	span1 := spi.Span{Major: 1, MinMinor: 0, MaxMinor: 0}
	manifests := map[string]spi.Manifest{
		"extensions/system/http": {
			Format: 2, ID: "system.http", SPI: span1,
			Units: []spi.Declaration{{
				ID: "system.http.accept", Register: "Register",
				Accepts: []spi.Contribution{{Slot: "transport.http.routes", Major: 1, To: "Routes"}},
			}},
		},
		"extensions/system/datastore": {
			Format: 2, ID: "system.datastore", SPI: span1,
			Units: []spi.Declaration{{
				ID: "system.datastore.coordinator", Register: "Register",
				Provides: []spi.Capability{{Name: "datastore.store", Version: ver1, From: "BindStore", Scoped: true}},
				Accepts:  []spi.Contribution{{Slot: "datastore.schemas", Major: 1, To: "Schemas"}},
			}},
		},
		"extensions/system/controlconfig": {
			Format: 2, ID: "system.controlconfig", SPI: span1,
			Units: []spi.Declaration{{
				ID: "system.controlconfig.store", Register: "Register",
				Accepts: []spi.Contribution{{Slot: "runtimecfg.schemas", Major: 1, To: "Schemas"}},
			}},
		},
		"extensions/system/maintenance": {
			Format: 2, ID: "system.maintenance", SPI: span1,
			Units: []spi.Declaration{{
				ID: "system.maintenance.run", Register: "Register",
				Accepts: []spi.Contribution{{Slot: "maintenance.inspect", Major: 1, To: "Inspectors"}},
			}},
		},
		"extensions/domains/library/assets": {
			Format: 2, ID: "domains.assets", SPI: span1,
			Units: []spi.Declaration{{
				ID: "domains.assets.inventory", Register: "Register",
				Accepts: []spi.Contribution{{Slot: "assets.uses", Major: 1, AfterContributors: true, To: "Uses"}},
			}},
		},
		"extensions/domains/identity/accounts": {
			Format: 2, ID: "domains.accounts", SPI: span1,
			Units: []spi.Declaration{{
				ID: "domains.accounts.http", Register: "Register",
				Requires: []spi.Need{
					{Name: "datastore.store", Range: span1, To: "In.Store"},
					{Name: "vanity.id-policy", Range: span1, Optional: true, Fallback: "empty", To: "In.Policy"},
				},
				Provides:    []spi.Capability{{Name: "accounts.directory", Version: ver1, From: "Out"}},
				Contributes: []spi.Contribution{{Slot: "transport.http.routes", Major: 1, IDs: []string{"GET /api/v1/accounts"}, To: "In.Routes"}},
			}},
		},
		"extensions/domains/video/videos": {
			Format: 2, ID: "domains.videos", SPI: span1,
			Units: []spi.Declaration{{
				ID: "domains.videos.http", Register: "Register",
				Requires: []spi.Need{
					{Name: "datastore.store", Range: span1, To: "In.Store"},
					{Name: "vanity.id-policy", Range: span1, Optional: true, Fallback: "empty", To: "In.Policy"},
				},
				Contributes: []spi.Contribution{
					{Slot: "transport.http.routes", Major: 1, IDs: []string{"GET /api/v1/videos"}, To: "In.Routes"},
					{Slot: "datastore.schemas", Major: 1, IDs: []string{"video-management"}, To: "In.Schemas"},
				},
			}},
		},
		"extensions/domains/site/atmosphere": {
			Format: 2, ID: "domains.atmosphere", SPI: span1,
			Units: []spi.Declaration{
				{
					ID: "domains.atmosphere.http", Register: "Register",
					Requires:    []spi.Need{{Name: "accounts.directory", Range: span1, To: "In.Accounts"}},
					Contributes: []spi.Contribution{{Slot: "transport.http.routes", Major: 1, IDs: []string{"GET /api/v1/atmosphere"}, To: "In.Routes"}},
				},
				{
					ID: "domains.atmosphere.schemas", Register: "RegisterSchemas",
					Contributes: []spi.Contribution{{Slot: "runtimecfg.schemas", Major: 1, IDs: []string{"atmosphere"}, To: "Schemas"}},
				},
			},
		},
		"extensions/domains/community/stickers": {
			Format: 2, ID: "domains.stickers", SPI: span1,
			Units: []spi.Declaration{
				{
					ID: "domains.stickers.http", Register: "Register",
					Contributes: []spi.Contribution{{Slot: "transport.http.routes", Major: 1, IDs: []string{"GET /api/v1/stickers"}, To: "Routes"}},
				},
				{
					ID: "domains.stickers.assets", Register: "RegisterAssets",
					Contributes: []spi.Contribution{{Slot: "assets.uses", Major: 1, IDs: []string{"stickers"}, To: "Uses"}},
				},
				{
					ID: "domains.stickers.inspect", Register: "RegisterInspect",
					Contributes: []spi.Contribution{{Slot: "maintenance.inspect", Major: 1, IDs: []string{"stickers"}, To: "Inspect"}},
				},
			},
		},
		"extensions/domains/community/vanity": {
			Format: 2, ID: "domains.vanity", SPI: span1,
			Units: []spi.Declaration{
				{
					ID: "domains.vanity.allocator-policy", Register: "RegisterPolicy",
					Requires: []spi.Need{{Name: "datastore.store", Range: span1, To: "Store"}},
					Provides: []spi.Capability{{Name: "vanity.id-policy", Version: ver1, From: "Policy"}},
				},
				{
					ID: "domains.vanity.http", Register: "RegisterHTTP",
					Requires:    []spi.Need{{Name: "accounts.directory", Range: span1, To: "In.Accounts"}},
					Contributes: []spi.Contribution{{Slot: "transport.http.routes", Major: 1, IDs: []string{"GET /api/v1/vanity"}, To: "In.Routes"}},
				},
			},
		},
	}

	profiles := []spi.Profile{
		{
			Format: 1, ID: "serverfull",
			Selected: []string{
				"system.http.accept",
				"system.datastore.coordinator",
				"system.controlconfig.store",
				"domains.accounts.http",
				"domains.videos.http",
				"domains.atmosphere.http",
				"domains.atmosphere.schemas",
				"domains.stickers.http",
				"domains.vanity.allocator-policy",
				"domains.vanity.http",
			},
		},
		{
			Format: 1, ID: "serverlite",
			Selected: []string{
				"system.http.accept",
				"system.datastore.coordinator",
				"system.controlconfig.store",
				"domains.accounts.http",
				"domains.videos.http",
				"domains.atmosphere.http",
				"domains.atmosphere.schemas",
				"domains.stickers.http",
				"domains.vanity.allocator-policy",
				"domains.vanity.http",
			},
		},
		{
			Format: 1, ID: "datamaintain",
			Selected: []string{
				"system.datastore.coordinator",
				"system.maintenance.run",
				"domains.assets.inventory",
				"domains.stickers.assets",
				"domains.stickers.inspect",
			},
		},
	}

	top, err := BuildTopology(manifests, profiles)
	if err != nil {
		t.Fatal(err)
	}
	return top
}

func TestImpactAnalyzerCouplingClasses(t *testing.T) {
	top := syntheticTopology(t)

	t.Run("class-1 pure additive leaf", func(t *testing.T) {
		plan := top.Analyze([]string{"backend/extensions/domains/site/atmosphere/internal/locales/zh-Hans.json"})
		if plan.Class != ImpactClassI {
			t.Fatalf("class = %s, want %s (%+v)", plan.Class, ImpactClassI, plan)
		}
		if len(plan.DownstreamLeaves) != 0 {
			t.Fatalf("unexpected downstream leaves: %v", plan.DownstreamLeaves)
		}
		if !slices.Equal(plan.AffectedProfiles, []string{"serverfull", "serverlite"}) {
			t.Fatalf("affected profiles = %v, want [serverfull serverlite]", plan.AffectedProfiles)
		}
		if !plan.NeedOpenAPICheck || !slices.Equal(plan.RemovalLeafNames, []string{"atmosphere"}) {
			t.Fatalf("expected openapi check and single removal target atmosphere, got %+v", plan)
		}
	})

	t.Run("class-2 multi-profile passive slot contributor", func(t *testing.T) {
		plan := top.Analyze([]string{"extensions/domains/community/stickers/extension.go"})
		if plan.Class != ImpactClassII {
			t.Fatalf("class = %s, want %s (%+v)", plan.Class, ImpactClassII, plan)
		}
		if !slices.Equal(plan.AffectedProfiles, []string{"datamaintain", "serverfull", "serverlite"}) {
			t.Fatalf("affected profiles = %v, want [datamaintain serverfull serverlite]", plan.AffectedProfiles)
		}
		if !strings.Contains(plan.CompatLiveRun, "TestDataMaintenanceCommandUsesPersistedAccountBinding") {
			t.Fatalf("expected datamaintain SQLite compat test in CompatLiveRun, got %q", plan.CompatLiveRun)
		}
	})

	t.Run("class-3 policy injector reverse propagates to core domains", func(t *testing.T) {
		plan := top.Analyze([]string{"extensions/domains/community/vanity/internal/policy/jump.go"})
		if plan.Class != ImpactClassIII {
			t.Fatalf("class = %s, want %s (%+v)", plan.Class, ImpactClassIII, plan)
		}
		for _, wantDownstream := range []string{
			"extensions/domains/identity/accounts",
			"extensions/domains/video/videos",
			"extensions/domains/site/atmosphere",
		} {
			if !slices.Contains(plan.DownstreamLeaves, wantDownstream) {
				t.Fatalf("missing downstream consumer %s in %v", wantDownstream, plan.DownstreamLeaves)
			}
		}
	})

	t.Run("base-l3 escalation on shared layer changes", func(t *testing.T) {
		for _, p := range []string{
			"backend/contracts/transport/route.go",
			"extensions/platform/webpolicy/extension.go",
			"kernel/host/app.go",
			"extensions/catalog/serverfull/run.go",
		} {
			plan := top.Analyze([]string{p})
			if plan.Class != ImpactBaseL3 {
				t.Errorf("%s: class = %s, want %s", p, plan.Class, ImpactBaseL3)
			}
		}
	})

	t.Run("docs-only change yields ImpactNone", func(t *testing.T) {
		plan := top.Analyze([]string{"backend/docs/README.md", "backend/extensions/README.md"})
		if plan.Class != ImpactNone {
			t.Fatalf("docs-only class = %s, want %s", plan.Class, ImpactNone)
		}
	})
}

func TestLiveRepositoryTopology(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	top, err := LoadTopology(root)
	if err != nil {
		t.Fatal(err)
	}
	secrets := top.Analyze([]string{NormalizeLeafFlag("domains/site/secrets")})
	if secrets.Class != ImpactClassI {
		t.Fatalf("live secrets class = %s, want %s (%+v)", secrets.Class, ImpactClassI, secrets)
	}
	accounts := top.Analyze([]string{NormalizeLeafFlag("domains/identity/accounts")})
	if accounts.Class != ImpactClassIII || len(accounts.DownstreamLeaves) == 0 {
		t.Fatalf("expected live accounts to be Class-III with consumers: %+v", accounts)
	}
}

func TestContextRippleProjectionAcrossChangeScales(t *testing.T) {
	top := syntheticTopology(t)

	hasRipple := func(ripples []ContextRipple, facet, target string) bool {
		for _, r := range ripples {
			if r.Facet == facet && r.Target == target {
				return true
			}
		}
		return false
	}

	t.Run("micro HTTP leaf change projects colocated openapi, README, and surface lock", func(t *testing.T) {
		plan := top.Analyze([]string{"extensions/domains/site/atmosphere/internal/http/handler.go"})
		for _, want := range [][2]string{
			{"http-contract-usage", "extensions/domains/site/atmosphere/openapi.yaml"},
			{"http-contract-usage", "extensions/domains/site/atmosphere/README.md"},
			{"http-contract-usage", "docs/specs/surface-lock.json"},
		} {
			if !hasRipple(plan.ContextRipples, want[0], want[1]) {
				t.Errorf("missing ripple (%s -> %s) in %+v", want[0], want[1], plan.ContextRipples)
			}
		}
	})

	t.Run("provider leaf manifest change projects downstream consumers and domain catalog", func(t *testing.T) {
		plan := top.Analyze([]string{"extensions/domains/identity/accounts/extension.json"})
		for _, want := range [][2]string{
			{"http-contract-usage", "extensions/domains/identity/accounts/openapi.yaml"},
			{"http-contract-usage", "extensions/domains/identity/accounts/README.md"},
			{"domain-topology", "docs/specs/domain-catalog.md"},
			{"spi-consumers", "extensions/domains/site/atmosphere"},
			{"spi-consumers", "extensions/domains/community/vanity"},
		} {
			if !hasRipple(plan.ContextRipples, want[0], want[1]) {
				t.Errorf("missing ripple (%s -> %s) in %+v", want[0], want[1], plan.ContextRipples)
			}
		}
	})

	t.Run("foundational transport and multi-store control-plane refactors project coupled specs", func(t *testing.T) {
		plan := top.Analyze([]string{
			"contracts/transport/envelope.go",
			"kernel/host/app.go",
			"extensions/system/storage/extension.go",
			"extensions/system/datastore/extension.go",
			"extensions/system/eventbus/extension.go",
			"extensions/system/controlconfig/extension.go",
		})
		for _, want := range [][2]string{
			{"base-architecture", "docs/specs/http-and-auth.md"},
			{"base-architecture", "contracts/transport/openapi-base.yaml"},
			{"base-architecture", "docs/architecture/kernel-and-lifecycle.md"},
			{"base-architecture", "docs/architecture/data-and-integrations.md"},
			{"base-architecture", "docs/specs/configuration.md"},
			{"base-architecture", "extensions/domains/site/runtimeconfig/README.md"},
		} {
			if !hasRipple(plan.ContextRipples, want[0], want[1]) {
				t.Errorf("missing ripple (%s -> %s) in %+v", want[0], want[1], plan.ContextRipples)
			}
		}
	})

	t.Run("dynamic config schema and datastore.schemas contributors project storage-control-plane ripples", func(t *testing.T) {
		plan := top.Analyze([]string{"extensions/domains/site/atmosphere/extension.go"})
		if !hasRipple(plan.ContextRipples, "storage-control-plane", "docs/specs/configuration.md") {
			t.Errorf("missing storage-control-plane ripple to configuration.md in %+v", plan.ContextRipples)
		}
		vidPlan := top.Analyze([]string{"extensions/domains/video/videos/extension.go"})
		if !hasRipple(vidPlan.ContextRipples, "storage-control-plane", "docs/specs/surface-lock.json") {
			t.Errorf("missing storage-control-plane ripple to surface-lock.json for datastore.schemas contributor in %+v", vidPlan.ContextRipples)
		}
	})
}
