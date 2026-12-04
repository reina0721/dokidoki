package arch_test

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type sharedVideoLoader struct {
	// Keys come from the parser body, including keys in duration tables.
	keys    map[string]bool
	callers []gateUnit
}

// Follow the actual typed references to the two parsers delegated by native
// video units. Only the literal positions inside their bodies can be credited
// to those callers. Every referencing function must be a registered loader.
func videoLoaderOwnership(t *testing.T, g *semanticGraph, inventory gateInventory) (map[string]bool, []string) {
	t.Helper()
	configKey := regexp.MustCompile("^[A-Z][A-Z0-9_]+$")
	registered := map[string][]gateUnit{}
	for _, unit := range inventory.declarations() {
		if unit.Load != "" {
			fn := product + "/" + unit.owner + "." + unit.Load
			registered[fn] = append(registered[fn], unit)
		}
	}
	const base = product + "/extensions/domains/video/videos/internal/"
	parsers := map[string]*sharedVideoLoader{}
	for _, name := range []string{"indexstate", "publicdetail"} {
		parsers[base+name+".Load"] = &sharedVideoLoader{keys: map[string]bool{}}
	}
	positions := map[string]bool{}
	for _, unit := range g.units {
		for _, decl := range unit.input.Decls {
			fn, _ := decl.(*ast.FuncDecl)
			var name string
			if fn != nil {
				obj, _ := unit.info.Defs[fn.Name].(*types.Func)
				name = semanticName(obj)
			}
			parser := parsers[name]
			for node := range ast.Preorder(decl) {
				if lit, ok := node.(*ast.BasicLit); ok && parser != nil && lit.Kind == token.STRING {
					key, err := strconv.Unquote(lit.Value)
					if err == nil && configKey.MatchString(key) {
						parser.keys[key] = true
						positions[g.files.Position(lit.Pos()).String()] = true
					}
				}
				id, ok := node.(*ast.Ident)
				if !ok {
					continue
				}
				target, _ := unit.info.Uses[id].(*types.Func)
				callee := parsers[semanticName(target)]
				if callee == nil {
					continue
				}
				bindings := registered[name]
				if len(bindings) == 0 {
					t.Fatalf("%s: %s references shared config outside a registered loader", unit.relative, name)
				}
				callee.callers = append(callee.callers, bindings...)
			}
		}
	}
	var missing []string
	for name, parser := range parsers {
		if len(parser.keys) == 0 || len(parser.callers) == 0 {
			t.Fatalf("%s has no verified config inputs or registered callers", name)
		}
		for key := range parser.keys {
			for _, caller := range parser.callers {
				if !slices.Contains(caller.Config, key) {
					missing = append(missing, fmt.Sprintf("%s: %s must declare %s read by %s", caller.file, caller.ID, key, name))
				}
			}
		}
	}
	return positions, missing
}

// Each mutated declaration drops one real key, including a dynamically indexed
// duration. The opposite engine and the other units retain all their keys.
func TestSharedVideoSettingsRequireEachCallerDeclaration(t *testing.T) {
	root := projectRoot(t)
	inventory := readGateInventory(t, root)
	wrong := map[string]string{
		"domains.videos.adapter.mongo.read":           "VIDEO_DETAIL_MODE",
		"domains.videos.adapter.sqlite.index-intents": "VIDEO_INDEX_REPAIR_LEASE",
	}
	keys := maps.Clone(wrong)
	for i, u := range inventory.all {
		if key, ok := keys[u.ID]; ok {
			if !slices.Contains(u.Config, key) {
				t.Fatal("control missing", u.ID, key)
			}
			inventory.all[i].Config = slices.DeleteFunc(slices.Clone(u.Config), func(s string) bool { return s == key })
			delete(keys, u.ID)
		}
	}
	if len(keys) != 0 {
		t.Fatal("missing loader declarations", keys)
	}
	_, missing := videoLoaderOwnership(t, productionSemantics(t, root), inventory)
	for id, key := range wrong {
		if !slices.ContainsFunc(missing, func(msg string) bool { return strings.Contains(msg, id+" must declare "+key+" ") }) {
			t.Fatalf("missing specific diagnostic for %s %s: %v", id, key, missing)
		}
	}
	if len(missing) != len(wrong) {
		t.Fatal(missing)
	}
}
