package qa_test

import (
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
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	maintenanceport "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa"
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

type captureTargets struct{ items []content.TargetResolver }

func (c *captureTargets) AddTargetResolver(r content.TargetResolver) error {
	c.items = append(c.items, r)
	return nil
}

type captureSpace struct{ items []content.SpaceProvider }

func (c *captureSpace) AddSpaceProvider(p content.SpaceProvider) error {
	c.items = append(c.items, p)
	return nil
}

type captureEmbeds struct{ items []content.EmbedResolver }

func (c *captureEmbeds) AddEmbedResolver(r content.EmbedResolver) error {
	c.items = append(c.items, r)
	return nil
}

type captureFeed struct{ items []content.FeedSource }

func (c *captureFeed) AddFeedSource(s content.FeedSource) error {
	c.items = append(c.items, s)
	return nil
}

type captureSearch struct{ items []content.SearchSource }

func (c *captureSearch) AddSearchSource(s content.SearchSource) error {
	c.items = append(c.items, s)
	return nil
}

type captureTagContent struct{ items []content.TagContentSource }

func (c *captureTagContent) AddTagContentSource(s content.TagContentSource) error {
	c.items = append(c.items, s)
	return nil
}

type captureModeration struct{ items []content.ModerationTarget }

func (c *captureModeration) AddModerationTarget(m content.ModerationTarget) error {
	c.items = append(c.items, m)
	return nil
}

type captureAssets struct{ items []media.Source }

func (c *captureAssets) AddSource(s media.Source) error { c.items = append(c.items, s); return nil }

type captureExports struct{ items []content.ExportSource }

func (c *captureExports) AddExportSource(s content.ExportSource) error {
	c.items = append(c.items, s)
	return nil
}

type captureCleanups struct{ items []content.CleanupHook }

func (c *captureCleanups) AddCleanupHook(h content.CleanupHook) error {
	c.items = append(c.items, h)
	return nil
}

type captureInspections struct{ items []maintenanceport.Inspection }

func (c *captureInspections) AddInspection(i maintenanceport.Inspection) error {
	c.items = append(c.items, i)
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

func collectYAMLProperties(node *yaml.Node, out map[string]bool) {
	if node == nil {
		return
	}
	if node.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(node.Content); i += 2 {
			k := node.Content[i].Value
			v := node.Content[i+1]
			if k == "properties" && v.Kind == yaml.MappingNode {
				for j := 0; j+1 < len(v.Content); j += 2 {
					out[v.Content[j].Value] = true
					collectYAMLProperties(v.Content[j+1], out)
				}
				continue
			}
			collectYAMLProperties(v, out)
		}
		return
	}
	for _, child := range node.Content {
		collectYAMLProperties(child, out)
	}
}

func TestManifestRoutesOpenAPIREADMEAndContributionsParity(t *testing.T) {
	var m spi.Manifest
	if err := manifestfile.Read(filepath.Join(".", "extension.json"), &m); err != nil {
		t.Fatal(err)
	}
	if m.ID != "domains.qa" {
		t.Fatalf("expected manifest ID domains.qa, got %q", m.ID)
	}
	if len(m.Units) != 10 {
		t.Fatalf("expected 10 units, got %d", len(m.Units))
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
	if err := qa.RegisterHTTP(qa.RouteInputs{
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

	// Verify all DTO json fields exist in openapi.yaml.
	var oaRoot yaml.Node
	if err := yaml.Unmarshal(rawOpenAPI, &oaRoot); err != nil {
		t.Fatal(err)
	}
	oaProps := map[string]bool{}
	collectYAMLProperties(&oaRoot, oaProps)

	fset := token.NewFileSet()
	dtoFile, err := parser.ParseFile(fset, filepath.Join(".", "internal", "http", "dto.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range dtoFile.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, spec := range gd.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok || st.Fields == nil {
				continue
			}
			for _, field := range st.Fields.List {
				if field.Tag == nil {
					continue
				}
				rawTag, err := strconv.Unquote(field.Tag.Value)
				if err != nil {
					continue
				}
				jsonTag := reflect.StructTag(rawTag).Get("json")
				name, _, _ := strings.Cut(jsonTag, ",")
				if name == "" || name == "-" {
					continue
				}
				if !oaProps[name] {
					t.Errorf("wire DTO field %q on %s missing from openapi.yaml", name, ts.Name.Name)
				}
			}
		}
	}

	// Verify README.md required sections and route coverage.
	readmeBytes, err := os.ReadFile(filepath.Join(".", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	readme := string(readmeBytes)
	for _, heading := range []string{"## 接口与鉴权", "## 能力详解与调用示例", "## 错误示范与排障"} {
		if !strings.Contains(readme, heading) {
			t.Errorf("README.md missing required section %q", heading)
		}
	}
	for id := range registered {
		if !strings.Contains(readme, id) {
			t.Errorf("README.md missing route %q", id)
		}
	}
	if !strings.Contains(readme, "admin.qa.moderate") {
		t.Errorf("README.md missing permission code admin.qa.moderate")
	}

	// Verify every thin entrypoint registers its declared contribution IDs cleanly without I/O.
	var setups captureSetup
	if err := qa.RegisterSetup(qa.SetupInputs{Schemas: &setups}); err != nil || len(setups.items) != 1 || setups.items[0].ID != "qa" {
		t.Fatalf("RegisterSetup: %+v err=%v", setups.items, err)
	}
	var schemas captureSchemas
	if err := qa.RegisterSchema(qa.SchemaInputs{Schemas: &schemas}); err != nil || len(schemas.items) != 1 || schemas.items[0].Namespace != "qa" {
		t.Fatalf("RegisterSchema: %+v err=%v", schemas.items, err)
	}
	var handlers captureHandlers
	var schedules captureSchedules
	if err := qa.RegisterWorker(qa.WorkerInputs{Handlers: &handlers, Schedules: &schedules}); err != nil || len(handlers.items) != 2 || len(schedules.items) != 1 {
		t.Fatalf("RegisterWorker: handlers=%+v schedules=%+v err=%v", handlers.items, schedules.items, err)
	}
	var targets captureTargets
	var sp captureSpace
	var emb captureEmbeds
	var fd captureFeed
	var sr captureSearch
	var tc captureTagContent
	var mod captureModeration
	if err := qa.RegisterContributions(qa.ContributionsInputs{
		CommentTargets: &targets,
		Space:          &sp,
		Embeds:         &emb,
		Feed:           &fd,
		Search:         &sr,
		TagContent:     &tc,
		Moderation:     &mod,
	}); err != nil {
		t.Fatalf("RegisterContributions: %v", err)
	}
	if len(targets.items) != 2 || len(sp.items) != 1 || len(emb.items) != 2 || len(fd.items) != 1 || len(sr.items) != 1 || sr.items[0].Kind != "qa" || len(tc.items) != 1 || len(mod.items) != 2 {
		t.Fatalf("unexpected contributions registered: targets=%d space=%d embeds=%d feed=%d search=%+v tags=%d mod=%d",
			len(targets.items), len(sp.items), len(emb.items), len(fd.items), sr.items, len(tc.items), len(mod.items))
	}
	var assets captureAssets
	if err := qa.RegisterAssets(qa.AssetInputs{Out: &assets}); err != nil || len(assets.items) != 1 || assets.items[0].ID != "qa" {
		t.Fatalf("RegisterAssets: %+v err=%v", assets.items, err)
	}
	var exports captureExports
	if err := qa.RegisterExport(qa.ExportInputs{Sources: &exports}); err != nil || len(exports.items) != 1 || exports.items[0].Filename != "qa-export.json" {
		t.Fatalf("RegisterExport: %+v err=%v", exports.items, err)
	}
	var cleanups captureCleanups
	if err := qa.RegisterCleanup(qa.CleanupInputs{Hooks: &cleanups}); err != nil || len(cleanups.items) != 1 || cleanups.items[0].ID != "qa" {
		t.Fatalf("RegisterCleanup: %+v err=%v", cleanups.items, err)
	}
	var inspections captureInspections
	if err := qa.RegisterIndexInspections(qa.InspectionInputs{Out: &inspections}); err != nil || len(inspections.items) != 1 || inspections.items[0].ID != "qa" {
		t.Fatalf("RegisterIndexInspections: %+v err=%v", inspections.items, err)
	}
}

func TestLocalesFiveLanguagesBidirectionalUsageAndNoHardcodedHan(t *testing.T) {
	locDir := filepath.Join(".", "internal", "locales")
	for _, file := range []string{"en.json", "zh-Hans.json", "zh-Hant.json", "ja.json", "ko.json"} {
		if _, err := os.Stat(filepath.Join(locDir, file)); err != nil {
			t.Fatalf("missing locale file %s: %v", file, err)
		}
	}
	keys, err := expression.ValidateCatalog("qa", os.DirFS(locDir))
	if err != nil {
		t.Fatalf("ValidateCatalog: %v", err)
	}

	codeRe := regexp.MustCompile(`^qa\.[a-z0-9_]+$`)
	used := map[string]bool{}
	err = filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "testdata" || d.Name() == "maintenance") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		file, parseErr := parser.ParseFile(fset, p, nil, 0)
		if parseErr != nil {
			return parseErr
		}
		isHTTP := strings.Contains(filepath.ToSlash(p), "internal/http/")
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
			if isHTTP {
				for _, r := range val {
					if unicode.Is(unicode.Han, r) {
						t.Errorf("%s: HTTP file contains hardcoded Han prose %q", fset.Position(lit.Pos()), val)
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
