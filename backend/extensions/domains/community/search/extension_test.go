package search_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	"go.yaml.in/yaml/v3"
)

type captureSetup struct{ items []datastore.SchemaSpec }

func (c *captureSetup) AddSchema(s datastore.SchemaSpec) error {
	c.items = append(c.items, s)
	return nil
}

type captureSchemas struct{ items []runtimecfg.SchemaSpec }

func (c *captureSchemas) AddSchema(s runtimecfg.SchemaSpec) error {
	c.items = append(c.items, s)
	return nil
}

type captureHandlers struct{ items []jobs.HandlerSpec }

func (c *captureHandlers) AddHandler(h jobs.HandlerSpec) error {
	c.items = append(c.items, h)
	return nil
}

type captureSchedules struct{ items []jobs.ScheduleSpec }

func (c *captureSchedules) AddSchedule(s jobs.ScheduleSpec) error {
	c.items = append(c.items, s)
	return nil
}

type captureExports struct{ sources []content.ExportSource }

func (c *captureExports) AddExportSource(s content.ExportSource) error {
	c.sources = append(c.sources, s)
	return nil
}

type captureCleanups struct{ hooks []content.CleanupHook }

func (c *captureCleanups) AddCleanupHook(h content.CleanupHook) error {
	c.hooks = append(c.hooks, h)
	return nil
}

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

	sources := search.NewSources()
	if err := sources.AddSearchSource(content.SearchSource{Kind: "video"}); err != nil {
		t.Fatal(err)
	}
	if got := sources.Kind(content.SearchSource{Kind: "Article"}); got != "article" {
		t.Fatalf("sources.Kind(Article) = %q, want article", got)
	}

	registered := captureRoutes{}
	if err := search.RegisterHTTP(search.RouteInputs{
		Routes:  registered,
		Sources: sources,
		Guard:   noopGuard{},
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

	var setups captureSetup
	if err := search.RegisterSetup(search.SetupInputs{Schemas: &setups}); err != nil || len(setups.items) != 1 || setups.items[0].ID != "search" {
		t.Fatalf("RegisterSetup: %+v err=%v", setups.items, err)
	}
	var schemas captureSchemas
	if err := search.RegisterSchema(search.SchemaInputs{Schemas: &schemas}); err != nil || len(schemas.items) != 1 || schemas.items[0].Namespace != "search" {
		t.Fatalf("RegisterSchema: %+v err=%v", schemas.items, err)
	}
	var idxHandlers captureHandlers
	if err := search.RegisterWorker(search.WorkerInputs{Handlers: &idxHandlers}); err != nil ||
		len(idxHandlers.items) != 1 || idxHandlers.items[0].ID != "search.index-document" {
		t.Fatalf("RegisterWorker: handlers=%+v err=%v", idxHandlers.items, err)
	}
	var hotHandlers captureHandlers
	var hotSchedules captureSchedules
	if err := search.RegisterHotWorker(search.HotWorkerInputs{Handlers: &hotHandlers, Schedules: &hotSchedules}); err != nil ||
		len(hotHandlers.items) != 1 || hotHandlers.items[0].ID != "search.refresh-hot-board" ||
		len(hotSchedules.items) != 1 || hotSchedules.items[0].ID != "search.refresh-hot-board-schedule" ||
		hotSchedules.items[0].CronExpr != "*/10 * * * *" {
		t.Fatalf("RegisterHotWorker: handlers=%+v schedules=%+v err=%v", hotHandlers.items, hotSchedules.items, err)
	}
	var exports captureExports
	if err := search.RegisterExport(search.ExportInputs{Sources: &exports}); err != nil || len(exports.sources) != 1 || exports.sources[0].Filename != "search-export.json" {
		t.Fatalf("RegisterExport: %+v err=%v", exports.sources, err)
	}
	var cleanups captureCleanups
	if err := search.RegisterCleanup(search.CleanupInputs{Hooks: &cleanups}); err != nil || len(cleanups.hooks) != 1 || cleanups.hooks[0].ID != "search" {
		t.Fatalf("RegisterCleanup: %+v err=%v", cleanups.hooks, err)
	}
}

func TestLocalesFiveLanguagesArchGuardsAndZeroJSONTagsOutsideHTTP(t *testing.T) {
	locDir := filepath.Join(".", "internal", "locales")
	for _, file := range []string{"en.json", "zh-Hans.json", "zh-Hant.json", "ja.json", "ko.json"} {
		if _, err := os.Stat(filepath.Join(locDir, file)); err != nil {
			t.Fatalf("missing locale file %s: %v", file, err)
		}
	}
	keys, err := expression.ValidateCatalog("search", os.DirFS(locDir))
	if err != nil {
		t.Fatalf("ValidateCatalog: %v", err)
	}

	codeRe := regexp.MustCompile(`^search\.[a-z0-9_]+$`)
	used := map[string]bool{}
	err = filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		rel := filepath.ToSlash(p)
		raw, readErr := os.ReadFile(p)
		if readErr != nil {
			return readErr
		}
		if !strings.HasPrefix(rel, "internal/http/") && strings.Contains(string(raw), `json:"`) {
			t.Errorf("%s: json struct tag forbidden outside internal/http/", rel)
		}
		fset := token.NewFileSet()
		file, parseErr := parser.ParseFile(fset, p, raw, 0)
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
			if unqErr != nil {
				return true
			}
			if strings.HasPrefix(rel, "internal/http/") || strings.HasPrefix(rel, "internal/store/") {
				for _, r := range val {
					if unicode.Is(unicode.Han, r) {
						t.Errorf("%s: hardcoded Han prose %q forbidden in HTTP/store package", fset.Position(lit.Pos()), val)
						break
					}
				}
			}
			if !codeRe.MatchString(val) {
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
