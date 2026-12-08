package federation_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/engine"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/http"
	"go.yaml.in/yaml/v3"
)

type captureSetups struct{ items []datastore.SchemaSpec }

func (c *captureSetups) AddSchema(s datastore.SchemaSpec) error {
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

type captureRoutes struct{ ids []string }

func (c *captureRoutes) AddRoute(r transport.Route) error { c.ids = append(c.ids, r.ID); return nil }

type captureExports struct{ items []content.ExportSource }

func (c *captureExports) AddExportSource(s content.ExportSource) error {
	c.items = append(c.items, s)
	return nil
}

type captureCleanup struct{ items []content.CleanupHook }

func (c *captureCleanup) AddCleanupHook(h content.CleanupHook) error {
	c.items = append(c.items, h)
	return nil
}

type noopGuard struct{}

func (noopGuard) Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(http.ResponseWriter, *http.Request) {}
}
func (noopGuard) RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(http.ResponseWriter, *http.Request) {}
}
func (noopGuard) RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(http.ResponseWriter, *http.Request) {}
}
func (noopGuard) RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(http.ResponseWriter, *http.Request) {}
}

func TestFederationExtensionRegistrationManifestParityAndSignRoundTrip(t *testing.T) {
	setups := &captureSetups{}
	if err := federation.RegisterSetup(federation.SetupInputs{Schemas: setups}); err != nil || len(setups.items) != 1 || setups.items[0].ID != "federation" {
		t.Fatalf("RegisterSetup: %+v err=%v", setups.items, err)
	}

	schemas := &captureSchemas{}
	if err := federation.RegisterSchema(federation.SchemaInputs{Schemas: schemas}); err != nil || len(schemas.items) != 1 || schemas.items[0].Namespace != "federation" {
		t.Fatalf("RegisterSchema: %+v err=%v", schemas.items, err)
	}

	stOut, err := federation.BindStore(federation.StoreInputs{})
	if err != nil || stOut.Store == nil {
		t.Fatalf("BindStore: %+v err=%v", stOut, err)
	}

	engOut, err := federation.BindEngine(federation.EngineInputs{Store: stOut.Store})
	if err != nil || engOut.Engine == nil {
		t.Fatalf("BindEngine: %+v err=%v", engOut, err)
	}

	handlers := &captureHandlers{}
	if err := federation.RegisterWorker(federation.WorkerInputs{
		Engine:   engOut.Engine,
		Handlers: handlers,
	}); err != nil || len(handlers.items) != 1 || handlers.items[0].ID != "federation.deliver-activity" {
		t.Fatalf("RegisterWorker: %+v err=%v", handlers.items, err)
	}

	routes := &captureRoutes{}
	if err := federation.RegisterHTTP(federation.RouteInputs{
		Routes: routes,
		Store:  stOut.Store,
		Engine: engOut.Engine,
		Guard:  noopGuard{},
	}); err != nil {
		t.Fatalf("RegisterHTTP: %v", err)
	}

	exports := &captureExports{}
	if err := federation.RegisterExport(federation.ExportInputs{Store: stOut.Store, Sources: exports}); err != nil || len(exports.items) != 1 || exports.items[0].ID != "federation" {
		t.Fatalf("RegisterExport: %+v err=%v", exports.items, err)
	}

	cleanups := &captureCleanup{}
	if err := federation.RegisterCleanup(federation.CleanupInputs{Store: stOut.Store, Hooks: cleanups}); err != nil || len(cleanups.items) != 1 || cleanups.items[0].ID != "federation" {
		t.Fatalf("RegisterCleanup: %+v err=%v", cleanups.items, err)
	}

	// Verify outbound SignActivityPubRequest -> inbound VerifyInboundSignature round-trip.
	pubPEM, privPEM, err := engine.GenerateRSAKeyPairPEM(nil)
	if err != nil {
		t.Fatalf("GenerateRSAKeyPairPEM: %v", err)
	}
	body := []byte(`{"type":"Create","actor":"https://doki.example/api/v1/federation/actors/alice"}`)
	req := httptest.NewRequest(http.MethodPost, "https://remote.example/inbox", bytes.NewReader(body))
	if err := federation.SignActivityPubRequest(req, body, "https://doki.example/api/v1/federation/actors/alice#main-key", privPEM, time.Now().UTC()); err != nil {
		t.Fatalf("SignActivityPubRequest: %v", err)
	}
	remote, err := httpapi.VerifyInboundSignature(t.Context(), req, body, "https://doki.example/api/v1/federation/actors/alice", time.Now(), func(_ context.Context, keyID string) (api.RemoteKey, error) {
		if keyID != "https://doki.example/api/v1/federation/actors/alice#main-key" {
			t.Fatalf("unexpected key ID: %q", keyID)
		}
		return api.RemoteKey{PublicKeyPEM: pubPEM}, nil
	})
	if err != nil || remote.PublicKeyPEM != pubPEM {
		t.Fatalf("VerifyInboundSignature failed: %v", err)
	}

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

	localeDir := filepath.Join("internal", "locales")
	for _, file := range []string{"en.json", "zh-Hans.json", "zh-Hant.json", "ja.json", "ko.json"} {
		if _, err := os.Stat(filepath.Join(localeDir, file)); err != nil {
			t.Fatalf("missing locale file %s: %v", file, err)
		}
	}
	keys, err := expression.ValidateCatalog("federation", os.DirFS(localeDir))
	if err != nil {
		t.Fatalf("ValidateCatalog(federation): %v", err)
	}
	if len(keys) == 0 {
		t.Fatal("expected non-empty federation locale catalog")
	}
}
