package arch_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
)

type ownershipUse struct{ Owner, File string }

// An exact key explicitly names the input it reads. Suffixes also match
// undeclared deployment keys, so each legacy exception needs an owner.
func unexpectedConfigSelector(owner, unit string, keys []string) string {
	for _, key := range keys {
		if !strings.Contains(key, "*") {
			continue
		}
		if key == "*_EMAIL_SENDER_ADDRESS" && owner == "extensions/integrations/maildelivery" &&
			unit == "integrations.mail-delivery.send" && slices.Contains(keys, "DOKIDOKI_EMAIL_SENDER_ADDRESS") {
			continue
		}
		return key
	}
	return ""
}

func TestLegacyConfigSelectorOwnership(t *testing.T) {
	tree := os.DirFS(projectRoot(t))
	for _, pattern := range registrationManifests {
		files, err := fs.Glob(tree, pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			data, err := fs.ReadFile(tree, file)
			if err != nil {
				t.Fatal(err)
			}
			var manifest struct {
				Units []struct {
					ID     string
					Config []string
				}
			}
			if err = json.Unmarshal(data, &manifest); err != nil {
				t.Fatal(err)
			}
			for _, u := range manifest.Units {
				if key := unexpectedConfigSelector(path.Dir(file), u.ID, u.Config); key != "" {
					t.Error(architectureDiagnostic(file, u.ID+" "+key, "use an exact owner-scoped configuration key; a legacy suffix requires a reviewed owner and canonical field"))
				}
			}
		}
	}
}

func TestLegacyConfigSelectorExamples(t *testing.T) {
	const owner = "extensions/integrations/maildelivery"
	const unit = "integrations.mail-delivery.send"
	const key = "DOKIDOKI_EMAIL_SENDER_ADDRESS"
	const alias = "*_EMAIL_SENDER_ADDRESS"
	for _, tc := range []struct {
		name, owner, unit string
		keys              []string
		want              string
	}{
		{"declared legacy sender", owner, unit, []string{key, alias}, ""},
		{"exact keys need no exception", "extensions/system/http", "system.http", []string{"PRIVATE_KEY"}, ""},
		{"missing canonical", owner, unit, []string{alias}, alias},
		{"wrong leaf", "extensions/system/http", unit, []string{key, alias}, alias},
		{"wrong unit in same leaf", owner, "integrations.mail-delivery.other", []string{key, alias}, alias},
		{"arbitrary secrets", owner, unit, []string{key, alias, "*_PASSWORD"}, "*_PASSWORD"},
		{"wide wildcard", owner, unit, []string{"*"}, "*"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := unexpectedConfigSelector(tc.owner, tc.unit, tc.keys); got != tc.want {
				t.Fatalf("rejected %q, want %q", got, tc.want)
			}
		})
	}
}

// A registered adapter owns both its binder and the matching private dialect
// implementation. A private directory with no manifest remains the leaf's
// responsibility. Config declarations therefore cannot bleed across providers.
func storageRegistration(tree fs.FS, file string) string {
	owner := leaf(file)
	sub := strings.TrimPrefix(file, owner+"/")
	for _, prefix := range []string{"adapters/", "internal/store/"} {
		if tail, ok := strings.CutPrefix(sub, prefix); ok {
			engine, _, _ := strings.Cut(tail, "/")
			adapter := path.Join(owner, "adapters", engine)
			if _, err := fs.Stat(tree, path.Join(adapter, "extension.json")); err == nil {
				return adapter
			}
		}
	}
	return owner
}

func TestSelectedResourceOwnership(t *testing.T) {
	root := projectRoot(t)
	selected := selectedLeaves(t, root, "serverfull")
	tree := os.DirFS(root)
	collections := map[string]ownershipUse{}
	readers := map[string][]ownershipUse{}
	configKey := regexp.MustCompile("^[A-Z][A-Z0-9_]+$")
	shared, missing := videoLoaderOwnership(t, productionSemantics(t, root), readGateInventory(t, root))
	for _, msg := range missing {
		t.Error(msg)
	}

	for owner := range selected {
		var manifest spi.Manifest
		if err := manifestfile.Read(filepath.Join(root, owner, "extension.json"), &manifest); err != nil {
			t.Fatal(err)
		}
		var proven map[string][]string
		if independentProjection(manifest) {
			proven = projectionReads(t, root, owner)
		}
		keys := map[string]bool{}
		for _, unit := range manifest.Units {
			for _, key := range unit.Config {
				keys[key] = true
			}
		}
		err := fs.WalkDir(tree, leaf(owner), func(file string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && d.Name() == "testdata" {
				return fs.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") || storageRegistration(tree, file) != owner {
				return nil
			}
			set := token.NewFileSet()
			src, err := parser.ParseFile(set, filepath.Join(root, file), nil, parser.ParseComments)
			if err != nil {
				return err
			}
			ast.Inspect(src, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				fn, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				at := 0
				switch fn.Sel.Name {
				case "Documents":
					at = 1
				case "Lookup", "Collection":
				default:
					return true
				}
				if len(call.Args) <= at {
					return true
				}
				lit, ok := call.Args[at].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				name, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatal(err)
				}
				pos := set.PositionFor(lit.Pos(), false).String()
				if fn.Sel.Name == "Lookup" {
					if (configKey.MatchString(name) || strings.Contains(name, "*")) && !keys[name] && !shared[pos] {
						t.Error(architectureDiagnostic(pos, name, "declare the configuration input in backend/"+owner+"/extension.json"))
					}
					return true
				}
				if names, ok := proven[pos]; ok {
					for _, resource := range names {
						use := ownershipUse{owner, file}
						if !slices.Contains(readers[resource], use) {
							readers[resource] = append(readers[resource], use)
						}
					}
					return true
				}
				// Sequence documents have distinct per-domain keys in the same collection.
				if name == "sequence-values" {
					return true
				}
				// Collection ownership belongs to the business leaf. Its versioned
				// export and its writer can be separate selected registration units.
				resourceOwner := leaf(owner)
				if previous, found := collections[name]; found && previous.Owner != resourceOwner {
					t.Error(architectureDiagnostic(pos, name, "use the collection owner's narrow projection or write port; other owner "+previous.Owner+" at "+previous.File))
				} else {
					collections[name] = ownershipUse{resourceOwner, file}
				}
				return true
			})
			for _, comments := range src.Comments {
				for _, comment := range comments.List {
					patterns, ok := strings.CutPrefix(comment.Text, "//go:embed ")
					if !ok {
						continue
					}
					for _, pattern := range strings.Fields(patterns) {
						paths, err := fs.Glob(os.DirFS(root), path.Join(path.Dir(file), strings.TrimPrefix(pattern, "all:")))
						if err != nil || len(paths) == 0 {
							t.Errorf("%s: unresolved embedded resource %q", set.Position(comment.Pos()), pattern)
						}
						for _, match := range paths {
							if !under(match, leaf(owner)) {
								t.Error(architectureDiagnostic(set.Position(comment.Pos()).String(), match, "keep assets within backend/"+owner))
							}
						}
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	writeMatrixEvidence(t, "collection-owners", collections)
	writeMatrixEvidence(t, "collection-readers", readers)
}
