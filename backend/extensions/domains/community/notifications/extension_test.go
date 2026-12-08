package notifications_test

import (
	"context"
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

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications"
	"github.com/reina0721/dokidoki/backend/kernel/host"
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

type captureUnits struct{ units []host.Unit }

func (c *captureUnits) Add(u host.Unit) error { c.units = append(c.units, u); return nil }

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

	registered := captureRoutes{}
	if err := notifications.RegisterHTTP(notifications.RouteInputs{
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

	// Verify thin entrypoints register declared IDs without performing I/O.
	var setups captureSetup
	if err := notifications.RegisterSetup(notifications.SetupInputs{Schemas: &setups}); err != nil || len(setups.items) != 1 || setups.items[0].ID != "notifications" {
		t.Fatalf("RegisterSetup: %+v err=%v", setups.items, err)
	}
	var schemas captureSchemas
	if err := notifications.RegisterSchema(notifications.SchemaInputs{Schemas: &schemas}); err != nil || len(schemas.items) != 1 || schemas.items[0].Namespace != "notifications" {
		t.Fatalf("RegisterSchema: %+v err=%v", schemas.items, err)
	}
	st, err := notifications.BindStore(notifications.StoreInputs{})
	if err != nil || st == nil {
		t.Fatalf("BindStore: st=%v err=%v", st, err)
	}
	var units captureUnits
	engOut, err := notifications.BindEngine(notifications.EngineInputs{
		Units: &units,
		Store: st,
	})
	if err != nil || engOut.Inbox == nil || engOut.Dispatcher == nil || len(units.units) != 1 || units.units[0].ID != "domains.notifications.engine" {
		t.Fatalf("BindEngine: out=%+v units=%+v err=%v", engOut, units.units, err)
	}

	// Verify cross-leaf structural compatibility of notifications.inbox@1 using unnamed structs.
	type foreignNotice = struct {
		RecipientAccountID string
		Category           string
		EventType          string
		ActorAccountID     string
		ActorUID           int64
		TargetKind         string
		TargetID           string
		Title              string
		Summary            string
		LinkPath           string
		Priority           string
	}
	type foreignFanout = struct {
		AuthorAccountID       string
		AuthorUID             int64
		EventType             string
		TargetKind            string
		TargetID              string
		Title                 string
		Summary               string
		LinkPath              string
		ExplicitSubscriberIDs []string
		UseSpecialFollowers   bool
	}
	type foreignInbox interface {
		Notify(context.Context, foreignNotice) error
		EnqueueFanout(context.Context, foreignFanout) error
	}
	var _ foreignInbox = engOut.Inbox

	var genHandlers captureHandlers
	if err := notifications.RegisterWorker(notifications.WorkerInputs{
		Dispatcher: engOut.Dispatcher,
		Handlers:   &genHandlers,
	}); err != nil || len(genHandlers.items) != 1 || genHandlers.items[0].ID != "notifications.fanout" || genHandlers.items[0].Queue != jobs.QueueGeneral {
		t.Fatalf("RegisterWorker: %+v err=%v", genHandlers.items, err)
	}

	var heavyHandlers captureHandlers
	var heavySchedules captureSchedules
	if err := notifications.RegisterDigestWorker(notifications.DigestWorkerInputs{
		Dispatcher: engOut.Dispatcher,
		Handlers:   &heavyHandlers,
		Schedules:  &heavySchedules,
	}); err != nil || len(heavyHandlers.items) != 1 || len(heavySchedules.items) != 1 || heavySchedules.items[0].CronExpr != "0 * * * *" || heavySchedules.items[0].Queue != jobs.QueueHeavy {
		t.Fatalf("RegisterDigestWorker: handlers=%+v schedules=%+v err=%v", heavyHandlers.items, heavySchedules.items, err)
	}

	var exports captureExports
	if err := notifications.RegisterExport(notifications.ExportInputs{Store: st, Sources: &exports}); err != nil || len(exports.sources) != 1 || exports.sources[0].ID != "notifications" {
		t.Fatalf("RegisterExport: %+v err=%v", exports.sources, err)
	}

	var cleanups captureCleanups
	if err := notifications.RegisterCleanup(notifications.CleanupInputs{Store: st, Hooks: &cleanups}); err != nil || len(cleanups.hooks) != 1 || cleanups.hooks[0].ID != "notifications" {
		t.Fatalf("RegisterCleanup: %+v err=%v", cleanups.hooks, err)
	}
}

func TestLocalesFiveLanguagesAndBidirectionalUsage(t *testing.T) {
	locDir := filepath.Join(".", "internal", "locales")
	for _, file := range []string{"en.json", "zh-Hans.json", "zh-Hant.json", "ja.json", "ko.json"} {
		if _, err := os.Stat(filepath.Join(locDir, file)); err != nil {
			t.Fatalf("missing locale file %s: %v", file, err)
		}
	}
	keys, err := expression.ValidateCatalog("notifications", os.DirFS(locDir))
	if err != nil {
		t.Fatalf("ValidateCatalog: %v", err)
	}

	codeRe := regexp.MustCompile(`^notifications\.[a-z0-9_]+$`)
	used := map[string]bool{}
	err = filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "testdata" || d.Name() == "maintenance" || d.Name() == "mailcopy") {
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
