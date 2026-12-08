package spigraph

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// ContextRipple describes a contract, usage manual, topology catalog, downstream consumer,
// or foundational specification coupled to an ImpactPlan via the static SPI/module graph.
type ContextRipple struct {
	Facet  string `json:"facet"`
	Target string `json:"target"`
	Reason string `json:"reason"`
}

// RippleProjector projects coupled context targets for one synchronization dimension.
// New dimensions register a projector without modifying existing projectors or skills.
type RippleProjector interface {
	FacetName() string
	Project(top *Topology, plan *ImpactPlan) []ContextRipple
}

var defaultRippleProjectors = []RippleProjector{
	httpTransportRippleProjector{},
	spiConsumerRippleProjector{},
	topologyCatalogRippleProjector{},
	controlPlaneStorageRippleProjector{},
	baseFoundationRippleProjector{},
}

func (t *Topology) projectContextRipples(plan *ImpactPlan) []ContextRipple {
	if plan == nil || len(plan.ChangedFiles) == 0 {
		return nil
	}
	type rippleKey struct{ facet, target string }
	byKey := map[rippleKey]ContextRipple{}
	for _, proj := range defaultRippleProjectors {
		for _, r := range proj.Project(t, plan) {
			if r.Facet == "" {
				r.Facet = proj.FacetName()
			}
			if r.Target == "" {
				continue
			}
			k := rippleKey{r.Facet, r.Target}
			if existing, ok := byKey[k]; ok {
				if !strings.Contains(existing.Reason, r.Reason) && r.Reason != "" {
					existing.Reason += "; " + r.Reason
					byKey[k] = existing
				}
				continue
			}
			byKey[k] = r
		}
	}
	if len(byKey) == 0 {
		return nil
	}
	out := make([]ContextRipple, 0, len(byKey))
	for _, r := range byKey {
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b ContextRipple) int {
		if c := cmp.Compare(a.Facet, b.Facet); c != 0 {
			return c
		}
		return cmp.Compare(a.Target, b.Target)
	})
	return out
}

func leafRouteFlags(top *Topology, leafDir string) (hasHTTP, hasStream bool) {
	m, ok := top.LeafManifests[leafDir]
	if !ok {
		return false, false
	}
	for _, u := range m.Units {
		for _, c := range u.Contributes {
			switch c.Slot {
			case "transport.http.routes":
				if len(c.IDs) > 0 {
					hasHTTP = true
				}
			case "transport.stream.routes":
				if len(c.IDs) > 0 {
					hasStream = true
				}
			}
		}
	}
	return hasHTTP, hasStream
}

type httpTransportRippleProjector struct{}

func (httpTransportRippleProjector) FacetName() string { return "http-contract-usage" }

func (httpTransportRippleProjector) Project(top *Topology, plan *ImpactPlan) []ContextRipple {
	var out []ContextRipple
	surfaceLockAdded := false
	for _, leaf := range plan.ChangedLeaves {
		hasHTTP, hasStream := leafRouteFlags(top, leaf)
		if !hasHTTP && !hasStream {
			continue
		}
		if hasHTTP {
			out = append(out, ContextRipple{
				Facet:  "http-contract-usage",
				Target: leaf + "/openapi.yaml",
				Reason: fmt.Sprintf("leaf %s contributes HTTP routes; keep request/response DTO schemas and security synced", leaf),
			})
		}
		out = append(out, ContextRipple{
			Facet:  "http-contract-usage",
			Target: leaf + "/README.md",
			Reason: fmt.Sprintf("leaf %s exposes external endpoints; keep route auth matrix, usage flows, anti-patterns, and error codes synced", leaf),
		})
		if !surfaceLockAdded {
			surfaceLockAdded = true
			out = append(out, ContextRipple{
				Facet:  "http-contract-usage",
				Target: "docs/specs/surface-lock.json",
				Reason: "refresh surface-lock.json when routes, OpenAPI fragments, config keys, runtimecfg/datastore schemas, or persisted store fields change",
			})
		}
	}
	return out
}

type spiConsumerRippleProjector struct{}

func (spiConsumerRippleProjector) FacetName() string { return "spi-consumers" }

func (spiConsumerRippleProjector) Project(top *Topology, plan *ImpactPlan) []ContextRipple {
	var out []ContextRipple
	changedSet := map[string]bool{}
	for _, l := range plan.ChangedLeaves {
		changedSet[l] = true
	}
	for _, consumer := range plan.DownstreamLeaves {
		out = append(out, ContextRipple{
			Facet:  "spi-consumers",
			Target: consumer,
			Reason: "transitive capability consumer of modified provider leaf",
		})
	}
	seenHosts := map[string]bool{}
	for _, link := range plan.SlotLinks {
		if !changedSet[link.Leaf] || link.HostLeaf == "" || link.HostLeaf == link.Leaf || seenHosts[link.HostLeaf] {
			continue
		}
		seenHosts[link.HostLeaf] = true
		out = append(out, ContextRipple{
			Facet:  "spi-consumers",
			Target: link.HostLeaf,
			Reason: fmt.Sprintf("passive contribution slot receiver (%s) for %s", link.Slot, link.Leaf),
		})
	}
	_ = top
	return out
}

type topologyCatalogRippleProjector struct{}

func (topologyCatalogRippleProjector) FacetName() string { return "domain-topology" }

func (topologyCatalogRippleProjector) Project(top *Topology, plan *ImpactPlan) []ContextRipple {
	var out []ContextRipple
	manifestTouched := false
	domainTouched := false
	configTouched := false

	for _, f := range plan.ChangedFiles {
		if strings.HasSuffix(f, "/extension.json") {
			manifestTouched = true
			if strings.HasPrefix(f, "extensions/domains/") {
				domainTouched = true
			}
		}
	}
	for _, leaf := range plan.ChangedLeaves {
		if m, ok := top.LeafManifests[leaf]; ok {
			for _, u := range m.Units {
				if len(u.Config) > 0 {
					configTouched = true
				}
			}
		}
	}

	if domainTouched {
		out = append(out, ContextRipple{
			Facet:  "domain-topology",
			Target: "docs/specs/domain-catalog.md",
			Reason: "domain extension manifest changed; verify leaf inventory, provided capabilities, and README/OpenAPI links",
		})
	}
	if manifestTouched && configTouched {
		out = append(out, ContextRipple{
			Facet:  "domain-topology",
			Target: "docs/specs/configuration.md",
			Reason: "config-bearing extension manifest changed; verify environment variable dictionary",
		})
	}
	if manifestTouched {
		out = append(out, ContextRipple{
			Facet:  "domain-topology",
			Target: "docs/specs/surface-lock.json",
			Reason: "extension manifest changed; verify route, configUnit, and dbSetup surface lock",
		})
	}
	return out
}

type controlPlaneStorageRippleProjector struct{}

func (controlPlaneStorageRippleProjector) FacetName() string { return "storage-control-plane" }

func (controlPlaneStorageRippleProjector) Project(top *Topology, plan *ImpactPlan) []ContextRipple {
	var out []ContextRipple
	for _, leaf := range plan.ChangedLeaves {
		m, ok := top.LeafManifests[leaf]
		if !ok {
			continue
		}
		contributesSchema := false
		contributesStorageProbe := false
		contributesStoreSetup := false
		for _, u := range m.Units {
			for _, c := range u.Contributes {
				switch c.Slot {
				case "runtimecfg.schemas":
					if len(c.IDs) > 0 {
						contributesSchema = true
					}
				case "storage.probes", "storage.probers", "storage.slot-reporters", "datastore.drivers", "controlconfig.backends":
					if len(c.IDs) > 0 {
						contributesStorageProbe = true
					}
				case "datastore.schemas":
					if len(c.IDs) > 0 {
						contributesStoreSetup = true
					}
				}
			}
		}
		if contributesSchema {
			out = append(out, ContextRipple{
				Facet:  "storage-control-plane",
				Target: "docs/specs/configuration.md",
				Reason: fmt.Sprintf("leaf %s contributes dynamic runtimecfg.schemas@1 namespaces; verify configuration dictionary and Console metadata", leaf),
			})
		}
		if contributesStorageProbe {
			out = append(out, ContextRipple{
				Facet:  "storage-control-plane",
				Target: "docs/architecture/data-and-integrations.md",
				Reason: fmt.Sprintf("leaf %s contributes storage probes/drivers/backends; verify multi-store readiness and driver topology documentation", leaf),
			})
		}
		if contributesStoreSetup {
			out = append(out, ContextRipple{
				Facet:  "storage-control-plane",
				Target: "docs/specs/surface-lock.json",
				Reason: fmt.Sprintf("leaf %s contributes datastore.schemas@1; verify persistence schema surface lock", leaf),
			})
		}
	}
	return out
}

type baseFoundationRippleProjector struct{}

func (baseFoundationRippleProjector) FacetName() string { return "base-architecture" }

func (baseFoundationRippleProjector) Project(_ *Topology, plan *ImpactPlan) []ContextRipple {
	if plan.Class != ImpactBaseL3 {
		return nil
	}
	var out []ContextRipple
	add := func(target, reason string) {
		out = append(out, ContextRipple{
			Facet:  "base-architecture",
			Target: target,
			Reason: reason,
		})
	}
	for _, f := range plan.ChangedFiles {
		switch {
		case strings.HasPrefix(f, "kernel/"):
			add("docs/architecture/kernel-and-lifecycle.md", "shared microkernel changed")
			add("docs/architecture/overview.md", "shared microkernel changed")
		case strings.HasPrefix(f, "contracts/spi/") || strings.HasPrefix(f, "extensions/assemble/"):
			add("docs/architecture/extension-autonomy.md", "SPI manifest or assembler protocol changed")
		case strings.HasPrefix(f, "contracts/transport/") ||
			strings.HasPrefix(f, "extensions/platform/webpolicy/") ||
			strings.HasPrefix(f, "extensions/platform/sessionguard/") ||
			strings.HasPrefix(f, "extensions/system/http/"):
			add("docs/specs/http-and-auth.md", "shared HTTP transport, envelope, or auth guard foundation changed")
			add("contracts/transport/openapi-base.yaml", "shared HTTP transport or auth scheme foundation changed")
		case strings.HasPrefix(f, "contracts/expression/") || strings.HasPrefix(f, "extensions/platform/expression/"):
			add("docs/specs/i18n-and-expression.md", "i18n negotiation or expression template foundation changed")
		case strings.HasPrefix(f, "contracts/infra/config/") || strings.HasPrefix(f, "extensions/system/config/"):
			add("docs/specs/configuration.md", "Tier 0 bootstrap configuration loader foundation changed")
		case strings.HasPrefix(f, "contracts/infra/runtimecfg/") || strings.HasPrefix(f, "extensions/system/controlconfig/"):
			add("docs/architecture/data-and-integrations.md", "Quadrant-0 dynamic configuration control plane changed")
			add("docs/specs/configuration.md", "control-plane configuration contract changed")
			add("extensions/domains/site/runtimeconfig/README.md", "control-plane admin contract changed; verify Console HTTP facade manual")
		case strings.HasPrefix(f, "contracts/infra/storage/") ||
			strings.HasPrefix(f, "contracts/infra/datastore/") ||
			strings.HasPrefix(f, "contracts/infra/eventbus/") ||
			strings.HasPrefix(f, "contracts/infra/transaction/") ||
			strings.HasPrefix(f, "extensions/system/storage/") ||
			strings.HasPrefix(f, "extensions/system/datastore/") ||
			strings.HasPrefix(f, "extensions/system/eventbus/") ||
			strings.HasPrefix(f, "extensions/system/auditstore/") ||
			strings.HasPrefix(f, "extensions/system/jobs/") ||
			strings.HasPrefix(f, "extensions/internal/") ||
			strings.HasPrefix(f, "extensions/integrations/"):
			add("docs/architecture/data-and-integrations.md", "multi-store router, engine-agnostic datastore, eventbus, job queue, or integration foundation changed")
			add("docs/specs/configuration.md", "storage topology or backend connection configuration changed")
		case strings.HasPrefix(f, "cmd/"):
			add("docs/guides/operations-and-release.md", "deliverable process entrypoint changed")
			add("docs/architecture/overview.md", "deliverable process mapping changed")
		case strings.HasPrefix(f, "tools/"):
			add("docs/guides/development-and-testing.md", "engineering toolchain changed; verify command liveness")
		}
	}
	return out
}
