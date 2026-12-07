package riskcontrol_test

import (
	"encoding/json"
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
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.yaml.in/yaml/v3"
)

type captureSetups struct{ items []docconn.Preparation }

func (c *captureSetups) AddSetup(p docconn.Preparation) error { c.items = append(c.items, p); return nil }

type captureSchemas struct{ items []runtimecfg.SchemaSpec }

func (c *captureSchemas) AddSchema(s runtimecfg.SchemaSpec) error {
	c.items = append(c.items, s)
	return nil
}

type captureRoutes struct{ ids []string }

func (c *captureRoutes) AddRoute(r transport.Route) error { c.ids = append(c.ids, r.ID); return nil }

type captureCaptchaGuards struct{ items []access.CaptchaGuard }

func (c *captureCaptchaGuards) AddCaptchaGuard(g access.CaptchaGuard) error {
	c.items = append(c.items, g)
	return nil
}

type captureJobs struct {
	handlers  []jobs.HandlerSpec
	schedules []jobs.ScheduleSpec
}

func (c *captureJobs) AddHandler(h jobs.HandlerSpec) error   { c.handlers = append(c.handlers, h); return nil }
func (c *captureJobs) AddSchedule(s jobs.ScheduleSpec) error { c.schedules = append(c.schedules, s); return nil }

type noopGuard struct{}

func (noopGuard) Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(http.ResponseWriter, *http.Request) {}
}
func (noopGuard) RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(http.ResponseWriter, *http.Request) {}
}

func TestRiskControlExtensionRegistrationManifestOpenAPIAndLocales(t *testing.T) {
	setups := &captureSetups{}
	if err := riskcontrol.RegisterSetup(riskcontrol.SetupInputs{Setups: setups}); err != nil || len(setups.items) != 1 || setups.items[0].ID != "riskcontrol" {
		t.Fatalf("RegisterSetup: %+v err=%v", setups.items, err)
	}

	schemas := &captureSchemas{}
	if err := riskcontrol.RegisterSchema(riskcontrol.SchemaInputs{Schemas: schemas}); err != nil || len(schemas.items) != 1 || schemas.items[0].Namespace != "riskcontrol" {
		t.Fatalf("RegisterSchema: %+v err=%v", schemas.items, err)
	}

	st, err := riskcontrol.BindStore(riskcontrol.StoreInputs{})
	if err != nil || st == nil {
		t.Fatalf("BindStore: st=%v err=%v", st, err)
	}

	hooks := riskcontrol.NewRollbackHooks()
	afSvc, err := riskcontrol.BindAntiFraud(riskcontrol.AntiFraudInputs{
		Store:         st,
		RollbackHooks: hooks,
	})
	if err != nil || afSvc == nil {
		t.Fatalf("BindAntiFraud: svc=%v err=%v", afSvc, err)
	}

	captchaGuards := &captureCaptchaGuards{}
	capEng, err := riskcontrol.RegisterCaptchaGuard(riskcontrol.CaptchaGuardInputs{
		Store:         st,
		CaptchaGuards: captchaGuards,
	})
	if err != nil || capEng == nil || len(captchaGuards.items) != 1 {
		t.Fatalf("RegisterCaptchaGuard: eng=%v guards=%d err=%v", capEng, len(captchaGuards.items), err)
	}

	routes := &captureRoutes{}
	if err := riskcontrol.RegisterHTTP(riskcontrol.RouteInputs{
		Routes:        routes,
		Store:         st,
		CaptchaEngine: capEng,
		AntiFraud:     afSvc,
		Guard:         noopGuard{},
	}); err != nil {
		t.Fatalf("RegisterHTTP: %v", err)
	}

	heavyJobs := &captureJobs{}
	if err := riskcontrol.RegisterWorker(riskcontrol.WorkerInputs{
		AntiFraud: afSvc,
		Handlers:  heavyJobs,
		Schedules: heavyJobs,
	}); err != nil {
		t.Fatalf("RegisterWorker: %v", err)
	}
	if len(heavyJobs.handlers) != 1 || heavyJobs.handlers[0].ID != "riskcontrol.antifraud-sweep" || heavyJobs.handlers[0].Queue != jobs.QueueHeavy {
		t.Fatalf("unexpected worker handler: %+v", heavyJobs.handlers)
	}
	if len(heavyJobs.schedules) != 1 || heavyJobs.schedules[0].ID != "riskcontrol.antifraud-schedule" || heavyJobs.schedules[0].CronExpr != "*/30 * * * *" {
		t.Fatalf("unexpected worker schedule: %+v", heavyJobs.schedules)
	}

	// Verify 1:1 route parity across RegisterHTTP, extension.json, and openapi.yaml.
	rawManifest, err := os.ReadFile("extension.json")
	if err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	var manifest struct {
		Units []struct {
			Contributes []struct {
				Slot string   `json:"slot"`
				IDs  []string `json:"ids"`
			} `json:"contributes"`
		} `json:"units"`
	}
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatalf("parse extension.json: %v", err)
	}
	var declaredRoutes []string
	for _, u := range manifest.Units {
		for _, c := range u.Contributes {
			if c.Slot == "transport.http.routes" {
				declaredRoutes = append(declaredRoutes, c.IDs...)
			}
		}
	}
	slices.Sort(routes.ids)
	slices.Sort(declaredRoutes)
	if !slices.Equal(routes.ids, declaredRoutes) {
		t.Fatalf("route mismatch between RegisterHTTP (%v) and extension.json (%v)", routes.ids, declaredRoutes)
	}

	rawOpenAPI, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatalf("read openapi.yaml: %v", err)
	}
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(rawOpenAPI, &doc); err != nil {
		t.Fatalf("parse openapi.yaml: %v", err)
	}
	var openAPIRoutes []string
	for p, methods := range doc.Paths {
		for m := range methods {
			openAPIRoutes = append(openAPIRoutes, strings.ToUpper(m)+" "+p)
		}
	}
	slices.Sort(openAPIRoutes)
	if !slices.Equal(declaredRoutes, openAPIRoutes) {
		t.Fatalf("route mismatch between extension.json (%v) and openapi.yaml (%v)", declaredRoutes, openAPIRoutes)
	}

	// Verify all 5 locale files exist and pass strict expression.ValidateCatalog + bidirectional usage parity.
	localeDir := filepath.Join("internal", "locales")
	for _, file := range []string{"en.json", "zh-Hans.json", "zh-Hant.json", "ja.json", "ko.json"} {
		if _, err := os.Stat(filepath.Join(localeDir, file)); err != nil {
			t.Fatalf("missing locale file %s: %v", file, err)
		}
	}
	keys, err := expression.ValidateCatalog("riskcontrol", os.DirFS(localeDir))
	if err != nil {
		t.Fatalf("ValidateCatalog(riskcontrol): %v", err)
	}
	codeRe := regexp.MustCompile(`^riskcontrol\.[a-z0-9_]+$`)
	used := map[string]bool{}
	err = filepath.WalkDir(".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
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
				t.Errorf("%s: code %q referenced in code but missing from en.json", fset.Position(lit.Pos()), val)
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
