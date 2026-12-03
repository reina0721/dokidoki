package arch_test

import (
	"slices"
	"strings"
	"testing"
)

func graphNeutralPorts(g gateInventory) portIssues {
	result := portIssues{}
	for _, u := range g.declarations() {
		route := false
		for _, s := range u.Contributes {
			route = route || s.Slot == "transport.http.routes"
		}
		check := func(role, key string) {
			if term := supplier(key); term != "" {
				result.add(u.owner, u.file, u.Register, "vendor "+role, key)
			}
		}
		for _, c := range u.Provides {
			check("capability", c.Name)
			if transitionalNative(c.Name) {
				result.add(u.owner, u.file, u.ID, "storage transition provider", c.Name)
			}
		}
		for _, n := range u.Requires {
			check("requirement", n.Name)
			if transitionalNative(n.Name) {
				result.add(u.owner, u.file, u.ID, "storage transition consumer", n.Name)
			}
			if route && strings.HasPrefix(n.Name, "mongo.") {
				result.add(u.owner, u.file, u.ID, "raw HTTP requirement", n.Name)
			}
		}
		for _, s := range u.Contributes {
			check("contribution", s.Slot)
		}
		for _, s := range u.Accepts {
			check("collection", s.Slot)
		}
	}
	return result
}

func transitionalNative(name string) bool {
	return name == "mongo.primary-probe" || name == "mongo.sequence" || name == "mongo.stable-key"
}

func TestNeutralPortsAndProviderNames(t *testing.T) {
	root := projectRoot(t)
	g := readGateInventory(t, root)
	issues := scanNeutralPorts(t, root, g)
	for k := range graphNeutralPorts(g) {
		issues[k] = true
	}
	var out []string
	for i := range issues {
		out = append(out, i.String())
	}
	slices.Sort(out)
	for _, s := range out {
		t.Error(s)
	}
	t.Logf("%d disallowed boundary findings", len(issues))
}
