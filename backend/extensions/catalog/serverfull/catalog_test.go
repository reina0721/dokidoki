package serverfull_test

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
)

func TestFullProfileAssignsResourcesAndRemainingBusinessOnce(t *testing.T) {
	c := serverfull.Catalog()
	graph, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	wantSelected := slices.Clone(c.Profile.Selected)
	slices.Sort(wantSelected)
	if len(slices.Compact(slices.Clone(wantSelected))) != len(wantSelected) {
		t.Fatalf("serverfull profile contains duplicate selected units: %v", wantSelected)
	}
	if got := slices.Sorted(maps.Keys(graph.Units)); !slices.Equal(got, wantSelected) {
		t.Fatalf("resolved owners %v do not match profile.json selection %v", got, wantSelected)
	}
	for slot, owner := range map[string]string{
		"transport.http.routes@1":         "system.http.accept",
		"transport.http.layers@1":         "system.http.accept",
		"transport.http.probes@1":         "domains.probes.http",
		"datastore.schemas@1":             "system.datastore.coordinator",
		"datastore.drivers@1":             "system.datastore.coordinator",
		"storage.probes@1":                "system.storage.readiness",
		"storage.probers@1":               "system.storage.readiness",
		"storage.slot-reporters@1":        "system.storage.readiness",
		"runtimecfg.schemas@1":            "system.controlconfig.store",
		"eventbus.subscribers@1":          "system.eventbus.relay",
		"expression.resources@1":          "platform.expression.renderer",
		"sessionguard.session-resolver@1": "platform.sessionguard",
		"sessionguard.permission-check@1": "platform.sessionguard",
		"http.private.log-command@1":      "system.http.log-control",
	} {
		if got := graph.Hosts[slot]; got != owner {
			t.Errorf("%s has receiver %s, want %s", slot, got, owner)
		}
	}
	// Enforce open-ended architectural wiring invariants across all selected units
	// rather than locking a closed-world list of domain unit IDs.
	singletonProviders := map[string]string{
		"storage.topology@1":        "system.storage.router",
		"storage.manager@1":         "system.storage.manager",
		"storage.write-readiness@1": "system.storage.readiness",
		"datastore.store@1":         "system.datastore.coordinator",
		"datastore.migrator@1":      "system.datastore.coordinator",
		"datastore.registry@1":      "system.datastore.coordinator",
		"eventbus.publisher@1":      "system.eventbus.relay",
		"runtimecfg.reader@1":       "system.controlconfig.store",
		"runtimecfg.flags@1":        "system.controlconfig.store",
		"runtimecfg.admin@1":        "system.controlconfig.store",
		"telemetry.logger@1":        "system.telemetry.logger",
		"telemetry.observe@1":       "system.observability.runtime",
		"telemetry.metrics@1":       "system.observability.runtime",
		"dependency.gates@1":        "system.dependency.channels",
		"audit.sink@1":              "system.auditstore.sink",
		"audit.recorder@1":          "platform.audit.recorder",
		"admission.policy@1":        "platform.webpolicy.admission",
		"webpolicy.responder@1":     "platform.webpolicy.json",
		"expression.renderer@1":     "platform.expression.renderer",
	}
	for consumer, deps := range graph.Providers {
		for capability, provider := range deps {
			if wantProvider, ok := singletonProviders[capability]; ok && provider != wantProvider {
				t.Errorf("%s requires %s from %s, want %s", consumer, capability, provider, wantProvider)
			}
		}
	}
	// Every selected external HTTP/network integration must route outbound calls through dependency gates.
	// Passive DataStore/ConfigStore driver plugins (integrations.datastore-*) and in-process wakeup adapters
	// are exempt from dependency.gates@1.
	for id, u := range graph.Units {
		if strings.HasPrefix(id, "integrations.") {
			if strings.HasPrefix(id, "integrations.datastore-") {
				continue
			}
			if strings.HasPrefix(id, "integrations.pubsub.") && strings.HasSuffix(id, "-wakeup") {
				// In-process wakeup adapters never dial out themselves; each must delegate to a dependency-gated broker.
				broker := graph.Providers[id]["realtime.broker@1"]
				if broker == "" || graph.Providers[broker]["dependency.gates@1"] != "system.dependency.channels" {
					t.Errorf("adapter %s must delegate through a dependency-gated broker, got %q", id, broker)
				}
			} else if got := graph.Providers[id]["dependency.gates@1"]; got != "system.dependency.channels" {
				t.Errorf("integration %s must bind dependency.gates@1 to system.dependency.channels, got %q", id, got)
			}
		}
		// Every selected unit declaring a mandatory requirement must have a resolved provider.
		for _, need := range u.Requires {
			if need.Optional {
				continue
			}
			capKey := fmt.Sprintf("%s@%d", need.Name, need.Range.Major)
			if graph.Providers[id][capKey] == "" {
				t.Errorf("%s has unresolved mandatory requirement %s", id, capKey)
			}
		}
	}
	c.NewBindings(&c)
	if c.Source == nil || len(c.Loaders) != 0 {
		t.Fatal("the full profile must use one shared source and scoped parsers")
	}
	for id, d := range graph.Units {
		if (c.SectionLoaders[id] != nil) != (d.Load != "") || (c.Bindings[id] != nil) != (d.Load == "") {
			t.Errorf("unit %s has a stale parser or register binding", id)
		}
	}
}

func TestFullPrimitiveConsumers(t *testing.T) {
	c := serverfull.Catalog()
	g, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct {
		capability, provider string
	}{
		{"random.bytes@1", "system.primitives.random"},
		{"random.strings@1", "system.primitives.random"},
		{"time.clock@1", "system.primitives.clock"},
		{"time.wait@1", "system.primitives.clock"},
	} {
		count := 0
		for consumer, deps := range g.Providers {
			provider, ok := deps[want.capability]
			if !ok {
				continue
			}
			count++
			if provider != want.provider {
				t.Errorf("%s resolves %s to %s, want %s", consumer, want.capability, provider, want.provider)
			}
		}
		if count == 0 {
			t.Errorf("%s has zero consumers in serverfull", want.capability)
		}
	}
}

func TestFullReadinessRequiresItsWriterBeforeConfiguration(t *testing.T) {
	c := serverfull.Catalog()
	graph, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	var contributors []string
	for owner, unit := range graph.Units {
		for _, contribution := range unit.Contributes {
			if contribution.Slot == "transport.http.probes" {
				for _, id := range contribution.IDs {
					contributors = append(contributors, owner+"/"+id)
				}
			}
		}
	}
	if !slices.Contains(contributors, "domains.probes.require-writer/storage.write") {
		t.Fatalf("full readiness missing writer probe contributor: %v", contributors)
	}
	c.Profile.Selected = slices.DeleteFunc(slices.Clone(c.Profile.Selected), func(id string) bool {
		return id == "system.storage.readiness"
	})
	plan, err := assemble.Build(t.Context(), c, func(context.Context, []string) (map[string]string, error) {
		t.Fatal("missing writer reached configuration")
		return nil, nil
	})
	if err == nil || !strings.Contains(err.Error(), "domains.probes.require-writer requires storage.write-readiness@1") || len(plan.Units) != 0 {
		t.Fatalf("missing writer did not fail before binding the listener: %v", err)
	}
}

func TestMailSelectionPreservesProofProvider(t *testing.T) {
	c := serverfull.Catalog()
	for _, withMail := range []bool{true, false} {
		if !withMail {
			c.Profile.Selected = slices.DeleteFunc(slices.Clone(c.Profile.Selected), func(id string) bool {
				return id == "domains.verification.http" || id == "domains.verification.mail"
			})
		}
		g, err := assemble.Resolve(c.Profile, c.Manifests)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := g.Units["domains.verification.proof"]; !ok {
			t.Fatal("proof provider must remain selected in both releases")
		}
		_, hasMail := g.Units["domains.verification.mail"]
		if hasMail != withMail {
			t.Fatalf("mail selected=%v, resolved=%v", withMail, hasMail)
		}
	}
}

func TestFullMailBindsItsOwnResourcesBeforeSending(t *testing.T) {
	c := serverfull.Catalog()
	g, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"domains.verification.resources", "platform.expression.renderer", "domains.verification.templates", "domains.verification.mail"}
	last := -1
	for _, unit := range want {
		pos := slices.Index(g.Order, unit)
		if pos <= last {
			t.Fatalf("preparation order for %s: %v", unit, g.Order)
		}
		last = pos
	}
	rendererPos := slices.Index(g.Order, "platform.expression.renderer")
	for id, unit := range g.Units {
		for _, item := range unit.Contributes {
			if item.Slot != "expression.resources" {
				continue
			}
			if slices.Index(g.Order, id) >= rendererPos {
				t.Errorf("resource contributor %s must prepare before platform.expression.renderer", id)
			}
			if _, cyclic := g.Providers[id]["expression.renderer@1"]; cyclic {
				t.Errorf("resource contributor %s must not depend on expression.renderer@1", id)
			}
		}
	}
	for consumer, needs := range g.Providers {
		if _, usesRenderer := needs["expression.renderer@1"]; usesRenderer {
			if slices.Index(g.Order, consumer) <= rendererPos {
				t.Errorf("renderer consumer %s must prepare after platform.expression.renderer", consumer)
			}
		}
	}
}
