package arch_test

import (
	"encoding/csv"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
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

func expiry(i portIssue) int {
	switch i.Rule {
	case "storage transition consumer", "storage transition provider", "public storage layout", "driver-shaped identity":
		return 5
	case "database field expression", "query operator", "native use", "native signature", "raw HTTP requirement":
		if strings.HasPrefix(i.Owner, "contracts/infra/maintenance") {
			return 5
		}
		return 6
	}
	return 0
}

// Each row records a concrete declaration plus every existing offending key,
// native symbol or operator at that site. A fixed or renamed site is stale;
// a new site or new detail at an old site fails independently.
func nativeDebt(t *testing.T, root string, issues portIssues) int {
	t.Helper()
	file, err := os.Open(filepath.Join(root, "tests/arch/testdata/neutral-debt.tsv"))
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	reader := csv.NewReader(file)
	reader.Comma = '\t'
	reader.Comment = '#'
	reader.FieldsPerRecord = 5
	count := 0
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		until, err := strconv.Atoi(row[0])
		location, symbol, rule := row[1], row[2], row[3]
		owner := leaf(path.Dir(location))
		if owner == "" && (strings.HasPrefix(location, "contracts/") || strings.HasPrefix(location, "kernel/")) {
			owner = path.Dir(location)
		}
		if err != nil || (until != 5 && until != 6) || owner == "" || symbol == "" || row[4] == "" {
			t.Fatalf("missing owner, deadline or symbols in %v", row)
		}
		for _, detail := range strings.Split(row[4], ", ") {
			item := portIssue{owner, location, symbol, rule, detail}
			if expiry(item) != until {
				t.Errorf("rule cannot be deferred to batch %d: %s", until, item.String())
			}
			if !issues[item] {
				t.Errorf("retired debt must shrink its record (batch %d): %s", until, item.String())
			}
			delete(issues, item)
		}
		count++
	}
	return count
}

func TestNeutralPortsAndProviderNames(t *testing.T) {
	root := projectRoot(t)
	g := readGateInventory(t, root)
	issues := scanNeutralPorts(t, root, g)
	for k := range graphNeutralPorts(g) {
		issues[k] = true
	}
	count := nativeDebt(t, root, issues)
	var out []string
	for i := range issues {
		out = append(out, i.String())
	}
	slices.Sort(out)
	for _, s := range out {
		t.Error(s)
	}
	t.Logf("%d named pending native sites, %d uncovered issues", count, len(issues))
}
