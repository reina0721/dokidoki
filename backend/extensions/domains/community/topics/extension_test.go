package topics_test

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	"go.yaml.in/yaml/v3"
)

type captureSetup struct{ items []docconn.Preparation }

func (c *captureSetup) AddSetup(p docconn.Preparation) error { c.items = append(c.items, p); return nil }

type captureSchemas struct{ items []runtimecfg.SchemaSpec }

func (c *captureSchemas) AddSchema(s runtimecfg.SchemaSpec) error {
	c.items = append(c.items, s)
	return nil
}

type captureMetadata struct{ providers []content.EmbedMetadataProvider }

func (c *captureMetadata) AddEmbedMetadataProvider(p content.EmbedMetadataProvider) error {
	c.providers = append(c.providers, p)
	return nil
}

type captureSearchSources struct{ sources []content.SearchSource }

func (c *captureSearchSources) AddSearchSource(s content.SearchSource) error {
	c.sources = append(c.sources, s)
	return nil
}

type captureAssets struct{ sources []media.Source }

func (c *captureAssets) AddSource(s media.Source) error { c.sources = append(c.sources, s); return nil }

type captureRoutes map[string]transport.Route

func (c captureRoutes) AddRoute(r transport.Route) error { c[r.ID] = r; return nil }

type noopGuard struct{}

func (noopGuard) Optional(fn func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, nil) }
}
func (noopGuard) RequireSession(fn func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, access.Principal{}) }
}
func (noopGuard) RequireActiveSession(fn func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, access.Principal{}) }
}
func (noopGuard) RequirePermission(_ string, fn func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, access.Principal{}) }
}
func (noopGuard) CheckCompliance(_ http.ResponseWriter, _ *http.Request, _ *access.Principal, _ string, _ bool) (access.ComplianceDecision, bool) {
	return access.ComplianceDecision{Allowed: true}, true
}

// siblingTopicEnsurer verifies structural compatibility of topics.ensure@1 without importing topics/api.
type siblingTopicRef = struct {
	TopicID        string
	Name           string
	NormalizedName string
	Created        bool
}

type siblingEnsureResult = struct {
	Topics      []siblingTopicRef
	LinkedCount int
}

type siblingTopicEnsurer interface {
	EnsureTopics(ctx context.Context, rawNames []string, creatorAccountID string, creatorUID int64) (siblingEnsureResult, error)
	ExtractAndEnsure(ctx context.Context, text string, creatorAccountID string, creatorUID int64) (siblingEnsureResult, error)
	EnsureAndLinkWork(ctx context.Context, rawNames []string, workKind, workID, authorAccountID string, authorUID int64, engagement int64, publishedAt int64) (siblingEnsureResult, error)
}

func TestManifestRoutesOpenAPIAndContributionsParity(t *testing.T) {
	var m spi.Manifest
	if err := manifestfile.Read(filepath.Join(".", "extension.json"), &m); err != nil {
		t.Fatal(err)
	}
	var manifestRoutes []string
	for _, u := range m.Units {
		for _, c := range u.Contributes {
			if c.Slot == "transport.http.routes" {
				manifestRoutes = append(manifestRoutes, c.IDs...)
			}
		}
	}

	registered := captureRoutes{}
	if err := topics.RegisterHTTP(topics.RouteInputs{
		Routes: registered,
		Guard:  noopGuard{},
	}); err != nil {
		t.Fatal(err)
	}
	if len(manifestRoutes) != len(registered) {
		t.Fatalf("route count mismatch: manifest=%d registered=%d", len(manifestRoutes), len(registered))
	}
	for _, id := range manifestRoutes {
		if _, ok := registered[id]; !ok {
			t.Errorf("manifest route %q missing from RegisterHTTP", id)
		}
	}
	for _, adminRoute := range []string{
		"PUT /api/v1/admin/topics/{topicRef}/hosts/{uid}",
		"DELETE /api/v1/admin/topics/{topicRef}/hosts/{uid}",
	} {
		rt, ok := registered[adminRoute]
		if !ok || rt.Permission != "admin.topics.manage" {
			t.Errorf("admin route %q permission = %q, want admin.topics.manage", adminRoute, rt.Permission)
		}
	}

	rawOpenAPI, err := os.ReadFile(filepath.Join(".", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(rawOpenAPI, &doc); err != nil {
		t.Fatal(err)
	}
	openAPIRoutes := map[string]bool{}
	for p, methods := range doc.Paths {
		for method := range methods {
			var upper string
			switch method {
			case "get":
				upper = http.MethodGet
			case "post":
				upper = http.MethodPost
			case "put":
				upper = http.MethodPut
			case "patch":
				upper = http.MethodPatch
			case "delete":
				upper = http.MethodDelete
			default:
				continue
			}
			openAPIRoutes[upper+" "+p] = true
		}
	}
	if len(openAPIRoutes) != len(registered) {
		t.Fatalf("OpenAPI parity mismatch: openapi=%d registered=%d", len(openAPIRoutes), len(registered))
	}
	for id := range registered {
		if !openAPIRoutes[id] {
			t.Errorf("registered route %q missing from openapi.yaml", id)
		}
	}

	// Verify BindStore exposes both topics.store@1 and structurally compatible topics.ensure@1.
	storeOut, err := topics.BindStore(topics.StoreInputs{})
	if err != nil || storeOut.Store == nil || storeOut.Ensure == nil {
		t.Fatalf("BindStore: out=%+v err=%v", storeOut, err)
	}
	var _ siblingTopicEnsurer = storeOut.Ensure

	// Verify every thin passive entrypoint registers its exact contribution IDs cleanly without I/O.
	var setups captureSetup
	if err := topics.RegisterSetup(topics.SetupInputs{Setups: &setups}); err != nil || len(setups.items) != 1 || setups.items[0].ID != "topics" {
		t.Fatalf("RegisterSetup: %+v err=%v", setups.items, err)
	}
	var schemas captureSchemas
	if err := topics.RegisterSchema(topics.SchemaInputs{Schemas: &schemas}); err != nil || len(schemas.items) != 1 || schemas.items[0].Namespace != "topics" {
		t.Fatalf("RegisterSchema: %+v err=%v", schemas.items, err)
	}
	var meta captureMetadata
	if err := topics.RegisterEmbedMetadata(topics.EmbedMetadataInputs{Store: storeOut.Store, Metadata: &meta}); err != nil || len(meta.providers) != 1 || meta.providers[0].Kind != "topic" {
		t.Fatalf("RegisterEmbedMetadata: %+v err=%v", meta.providers, err)
	}
	var searchSources captureSearchSources
	if err := topics.RegisterSearchSource(topics.SearchSourceInputs{Store: storeOut.Store, Sources: &searchSources}); err != nil || len(searchSources.sources) != 1 || searchSources.sources[0].Kind != "topic" {
		t.Fatalf("RegisterSearchSource: %+v err=%v", searchSources.sources, err)
	}
	var assets captureAssets
	if err := topics.RegisterAssets(topics.AssetInputs{Out: &assets}); err != nil || len(assets.sources) != 1 || assets.sources[0].ID != "topics" {
		t.Fatalf("RegisterAssets: %+v err=%v", assets.sources, err)
	}
}

func TestLocalesFiveLanguagesAndBidirectionalUsage(t *testing.T) {
	locDir := filepath.Join(".", "internal", "locales")
	for _, file := range []string{"en.json", "zh-Hans.json", "zh-Hant.json", "ja.json", "ko.json"} {
		if _, err := os.Stat(filepath.Join(locDir, file)); err != nil {
			t.Fatalf("missing locale file %s: %v", file, err)
		}
	}
	keys, err := expression.ValidateCatalog("topics", os.DirFS(locDir))
	if err != nil {
		t.Fatalf("ValidateCatalog: %v", err)
	}

	codeRe := regexp.MustCompile(`^topics\.[a-z0-9_]+$`)
	used := map[string]bool{}
	err = filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		file, parseErr := parser.ParseFile(fset, p, nil, 0)
		if parseErr != nil {
			return parseErr
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Define" {
					return false
				}
			}
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			val, unqErr := strconv.Unquote(lit.Value)
			if unqErr != nil || !codeRe.MatchString(val) {
				return true
			}
			used[val] = true
			if !slices.Contains(keys, val) {
				t.Errorf("%s: code %q missing from en.json", fset.Position(lit.Pos()), val)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range keys {
		if !used[k] {
			t.Errorf("orphan locale key %q never referenced in production code", k)
		}
	}
}

func TestTopicsLeafStaticArchGuardSelfCheck(t *testing.T) {
	vendorNeedles := []string{"mongo", "mongodb", "bson", "cloudflare", "elastic", "redis", "nats", "sqlite", "postgres", "mysql", "smtp", "zipkin"}
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		rel := filepath.ToSlash(p)
		inHTTP := strings.HasPrefix(rel, "internal/http/")
		inStore := strings.HasPrefix(rel, "internal/store/")

		fset := token.NewFileSet()
		file, parseErr := parser.ParseFile(fset, p, nil, parser.ParseComments)
		if parseErr != nil {
			return parseErr
		}
		for _, imp := range file.Imports {
			dep, _ := strconv.Unquote(imp.Path.Value)
			if dep == "container/list" || dep == "container/ring" || strings.HasPrefix(dep, "golang.org/x/sync/singleflight") {
				t.Errorf("%s: forbidden hand-rolled wheel import %s", rel, dep)
			}
			if inHTTP && (strings.Contains(dep, "/internal/store") || strings.HasPrefix(dep, "go.mongodb.org/mongo-driver")) {
				t.Errorf("%s: internal/http must not import %s", rel, dep)
			}
			if !inStore && strings.HasPrefix(dep, "go.mongodb.org/mongo-driver") {
				t.Errorf("%s: mongo driver must stay inside internal/store", rel)
			}
		}

		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Name.Name == "init" {
					t.Errorf("%s: init() is forbidden", rel)
				}
			case *ast.GenDecl:
				if d.Tok == token.VAR {
					for _, sp := range d.Specs {
						vs := sp.(*ast.ValueSpec)
						if _, ok := vs.Type.(*ast.MapType); ok {
							t.Errorf("%s: package-level map %s is forbidden", rel, vs.Names[0].Name)
						}
						for _, expr := range vs.Values {
							if lit, ok := expr.(*ast.CompositeLit); ok {
								if _, ok := lit.Type.(*ast.MapType); ok {
									t.Errorf("%s: package-level map literal %s is forbidden", rel, vs.Names[0].Name)
								}
							}
						}
					}
				}
			}
		}

		ast.Inspect(file, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.Field:
				if node.Tag != nil {
					tag, _ := strconv.Unquote(node.Tag.Value)
					if !inHTTP {
						if _, ok := reflect.StructTag(tag).Lookup("json"); ok {
							t.Errorf("%s:%d: json struct tag forbidden outside internal/http/", rel, fset.Position(node.Pos()).Line)
						}
					}
					if !inStore {
						if _, ok := reflect.StructTag(tag).Lookup("bson"); ok {
							t.Errorf("%s:%d: bson struct tag forbidden outside internal/store/", rel, fset.Position(node.Pos()).Line)
						}
					}
				}
			case *ast.CallExpr:
				if sel, ok := node.Fun.(*ast.SelectorExpr); ok {
					if sel.Sel.Name == "WithValue" || sel.Sel.Name == "Value" {
						if id, ok := sel.X.(*ast.Ident); ok && id.Name == "context" {
							t.Errorf("%s:%d: context.%s is forbidden", rel, fset.Position(node.Pos()).Line, sel.Sel.Name)
						}
					}
					if id, ok := sel.X.(*ast.Ident); ok && id.Name == "audit" && (sel.Sel.Name == "Define" || sel.Sel.Name == "Ref") {
						if len(node.Args) == 0 {
							t.Errorf("%s:%d: audit.%s missing static literal", rel, fset.Position(node.Pos()).Line, sel.Sel.Name)
						} else if lit, ok := node.Args[0].(*ast.BasicLit); !ok || lit.Kind != token.STRING {
							t.Errorf("%s:%d: audit.%s must take a static string literal", rel, fset.Position(node.Pos()).Line, sel.Sel.Name)
						}
					}
				}
			case *ast.BasicLit:
				if node.Kind == token.STRING {
					val, unqErr := strconv.Unquote(node.Value)
					if unqErr == nil {
						for _, r := range val {
							if unicode.Is(unicode.Han, r) {
								t.Errorf("%s:%d: hardcoded Han literal %q forbidden", rel, fset.Position(node.Pos()).Line, val)
								break
							}
						}
						if !inStore {
							lower := strings.ToLower(val)
							for _, needle := range vendorNeedles {
								if strings.Contains(lower, needle) {
									t.Errorf("%s:%d: vendor term %q forbidden outside internal/store/", rel, fset.Position(node.Pos()).Line, needle)
								}
							}
						}
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
