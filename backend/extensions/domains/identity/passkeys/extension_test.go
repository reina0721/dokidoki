package passkeys_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	maintport "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/internal/config"
	"go.yaml.in/yaml/v3"
)

type captureSetups struct{ items []datastore.SchemaSpec }

func (c *captureSetups) AddSchema(p datastore.SchemaSpec) error { c.items = append(c.items, p); return nil }

type captureSchemas struct{ items []runtimecfg.SchemaSpec }

func (c *captureSchemas) AddSchema(s runtimecfg.SchemaSpec) error {
	c.items = append(c.items, s)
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

type captureInspections struct{ items []maintport.Inspection }

func (c *captureInspections) AddInspection(i maintport.Inspection) error {
	c.items = append(c.items, i)
	return nil
}

type noopGuard struct{}

func (noopGuard) RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(http.ResponseWriter, *http.Request) {}
}
func (noopGuard) RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(http.ResponseWriter, *http.Request) {}
}
func (noopGuard) RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(http.ResponseWriter, *http.Request) {}
}
func (noopGuard) RequireBearerOnly(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(http.ResponseWriter, *http.Request) {}
}

type noopCookies struct{}

func (noopCookies) SetSession(http.ResponseWriter, string, time.Duration) {}

type stubRuntimeReader struct{ raw []byte }

func (s stubRuntimeReader) GetRaw(_ context.Context, _ string) ([]byte, int64, bool, error) {
	if len(s.raw) == 0 {
		return nil, 0, false, nil
	}
	return s.raw, 1, true, nil
}

func TestPasskeysExtensionRegistrationAndManifestParity(t *testing.T) {
	setups := &captureSetups{}
	if err := passkeys.RegisterSetup(passkeys.SetupInputs{Schemas: setups}); err != nil || len(setups.items) != 1 || setups.items[0].ID != "passkeys" {
		t.Fatalf("RegisterSetup: %+v err=%v", setups.items, err)
	}

	schemas := &captureSchemas{}
	if err := passkeys.RegisterSchema(passkeys.SchemaInputs{Schemas: schemas}); err != nil || len(schemas.items) != 1 || schemas.items[0].Namespace != "passkeys" {
		t.Fatalf("RegisterSchema: %+v err=%v", schemas.items, err)
	}
	if len(schemas.items[0].Fields) != 7 {
		t.Fatalf("expected 7 runtimecfg fields, got %d", len(schemas.items[0].Fields))
	}

	stOut, err := passkeys.BindStore(passkeys.StoreInputs{})
	if err != nil || stOut.Store == nil {
		t.Fatalf("BindStore: %+v err=%v", stOut, err)
	}

	staticCfg, err := passkeys.LoadStaticSettings(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("LoadStaticSettings(dev): %v", err)
	}
	if staticCfg.RPID != "localhost" || len(staticCfg.RPOrigins) == 0 {
		t.Fatalf("expected dev localhost fallback, got %+v", staticCfg)
	}

	routes := &captureRoutes{}
	if err := passkeys.RegisterHTTP(passkeys.RouteInputs{
		Settings: staticCfg,
		Routes:   routes,
		Store:    stOut.Store,
		Guard:    noopGuard{},
		Cookies:  noopCookies{},
	}); err != nil {
		t.Fatalf("RegisterHTTP: %v", err)
	}

	exports := &captureExports{}
	if err := passkeys.RegisterExport(passkeys.ExportInputs{Store: stOut.Store, Sources: exports}); err != nil || len(exports.items) != 1 || exports.items[0].ID != "passkeys" {
		t.Fatalf("RegisterExport: %+v err=%v", exports.items, err)
	}

	cleanups := &captureCleanup{}
	if err := passkeys.RegisterCleanup(passkeys.CleanupInputs{Store: stOut.Store, Hooks: cleanups}); err != nil || len(cleanups.items) != 1 || cleanups.items[0].ID != "passkeys" {
		t.Fatalf("RegisterCleanup: %+v err=%v", cleanups.items, err)
	}

	inspections := &captureInspections{}
	if err := passkeys.RegisterIndexInspections(passkeys.InspectionInputs{Out: inspections}); err != nil || len(inspections.items) != 1 || inspections.items[0].ID != "passkeys" {
		t.Fatalf("RegisterIndexInspections: %+v err=%v", inspections.items, err)
	}

	rawManifest, err := os.ReadFile("extension.json")
	if err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	var manifest struct {
		ID    string `json:"id"`
		Units []struct {
			ID          string `json:"id"`
			Contributes []struct {
				Slot string   `json:"slot"`
				IDs  []string `json:"ids"`
			} `json:"contributes"`
		} `json:"units"`
	}
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatalf("parse extension.json: %v", err)
	}
	if manifest.ID != "domains.passkeys" || len(manifest.Units) != 7 {
		t.Fatalf("unexpected manifest id=%q units=%d", manifest.ID, len(manifest.Units))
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
	keys, err := expression.ValidateCatalog("passkeys", os.DirFS(localeDir))
	if err != nil {
		t.Fatalf("ValidateCatalog(passkeys): %v", err)
	}
	if len(keys) == 0 {
		t.Fatal("expected non-empty passkeys locale catalog")
	}
}

func TestStaticAndDynamicConfigDerivation(t *testing.T) {
	// Derive from SERVER_ROOT_URL + CORS_ALLOWED_ORIGINS in prod.
	prodCfg, err := passkeys.LoadStaticSettings(t.Context(), configport.Values{
		"SERVER_ENV":           "prod",
		"SERVER_ROOT_URL":      ".dokidoki.example",
		"CORS_ALLOWED_ORIGINS": "https://app.dokidoki.example, https://console.dokidoki.example",
		"WEBAUTHN_RP_NAME":     "DokiDoki Prod",
	})
	if err != nil {
		t.Fatalf("LoadStaticSettings(prod): %v", err)
	}
	if prodCfg.RPID != "dokidoki.example" || prodCfg.RPName != "DokiDoki Prod" {
		t.Fatalf("unexpected prod config: %+v", prodCfg)
	}
	for _, want := range []string{"https://app.dokidoki.example", "https://console.dokidoki.example", "https://dokidoki.example"} {
		if !slices.Contains(prodCfg.RPOrigins, want) {
			t.Fatalf("expected origin %q in %v", want, prodCfg.RPOrigins)
		}
	}

	// Explicit WEBAUTHN_RP_ID and WEBAUTHN_RP_ORIGINS take precedence.
	explicit, err := passkeys.LoadStaticSettings(t.Context(), configport.Values{
		"SERVER_ENV":          "prod",
		"SERVER_ROOT_URL":     "https://other.example",
		"WEBAUTHN_RP_ID":      "auth.example.com",
		"WEBAUTHN_RP_ORIGINS": "https://login.auth.example.com",
	})
	if err != nil {
		t.Fatalf("LoadStaticSettings(explicit): %v", err)
	}
	if explicit.RPID != "auth.example.com" || !slices.Equal(explicit.RPOrigins, []string{"https://login.auth.example.com"}) {
		t.Fatalf("unexpected explicit config: %+v", explicit)
	}

	// Invalid explicit RP ID or wildcard origin returns FieldError.
	if _, err := passkeys.LoadStaticSettings(t.Context(), configport.Values{"WEBAUTHN_RP_ID": "https://bad:8080"}); err == nil {
		t.Fatal("expected error for invalid WEBAUTHN_RP_ID")
	}
	if _, err := passkeys.LoadStaticSettings(t.Context(), configport.Values{"WEBAUTHN_RP_ORIGINS": "https://*.example.com"}); err == nil {
		t.Fatal("expected error for wildcard WEBAUTHN_RP_ORIGINS")
	}

	// Dynamic config normalization and static RPName fallback.
	dyn := config.Load(t.Context(), stubRuntimeReader{raw: []byte(`{"maxCredentialsPerAccount":999,"challengeTTLSeconds":10,"userVerification":"invalid","attestationPreference":"direct"}`)}, "Custom RP")
	if dyn.RPDisplayName != "Custom RP" {
		t.Fatalf("expected static RPName fallback, got %q", dyn.RPDisplayName)
	}
	if dyn.MaxCredentialsPerAccount != config.MaxCredentialsPerAccount {
		t.Fatalf("expected clamped maxCredentialsPerAccount=%d, got %d", config.MaxCredentialsPerAccount, dyn.MaxCredentialsPerAccount)
	}
	if dyn.ChallengeTTLSeconds != config.DefaultChallengeTTLSeconds {
		t.Fatalf("expected fallback challengeTTLSeconds=%d, got %d", config.DefaultChallengeTTLSeconds, dyn.ChallengeTTLSeconds)
	}
	if dyn.UserVerification != config.DefaultUserVerification || dyn.AttestationPreference != "direct" {
		t.Fatalf("unexpected enum normalization: uv=%q att=%q", dyn.UserVerification, dyn.AttestationPreference)
	}
}

func TestAndroidAPKKeyHashOriginsPreserveExactCaseAndRejectInvalid(t *testing.T) {
	// 32-byte SHA-256 digest encoded as 43-char unpadded Base64URL with mixed uppercase/lowercase/URL chars (- and _).
	const validMixedCaseHash = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789-_AbCdE"
	const validAndroidOrigin = "android:apk-key-hash:" + validMixedCaseHash

	cfg, err := passkeys.LoadStaticSettings(t.Context(), configport.Values{
		"SERVER_ENV":          "prod",
		"WEBAUTHN_RP_ORIGINS": validAndroidOrigin + ", https://DokiDoki.Example",
	})
	if err != nil {
		t.Fatalf("LoadStaticSettings(android origin): %v", err)
	}
	if cfg.RPID != "dokidoki.example" {
		t.Fatalf("expected RPID derived from HTTP origin skipping android origin, got %q", cfg.RPID)
	}
	wantOrigins := []string{validAndroidOrigin, "https://dokidoki.example"}
	if !slices.Equal(cfg.RPOrigins, wantOrigins) {
		t.Fatalf("RPOrigins = %v, want exact case-preserved %v", cfg.RPOrigins, wantOrigins)
	}

	// Hybrid custom-scheme origins in CORS_ALLOWED_ORIGINS must not break fallback derivation.
	hybridFallback, err := passkeys.LoadStaticSettings(t.Context(), configport.Values{
		"SERVER_ENV":           "prod",
		"SERVER_ROOT_URL":      "https://dokidoki.example",
		"CORS_ALLOWED_ORIGINS": "https://app.dokidoki.example, tauri://localhost, capacitor://localhost",
	})
	if err != nil {
		t.Fatalf("LoadStaticSettings with hybrid CORS_ALLOWED_ORIGINS failed: %v", err)
	}
	if !slices.Equal(hybridFallback.RPOrigins, []string{"https://app.dokidoki.example", "https://dokidoki.example"}) {
		t.Fatalf("unexpected hybrid fallback RPOrigins: %v", hybridFallback.RPOrigins)
	}

	// Reject padding, wrong byte length, standard base64 +/, whitespace, wildcards, or empty hash.
	for _, bad := range []string{
		"android:apk-key-hash:",
		"android:apk-key-hash:" + validMixedCaseHash + "=",
		"android:apk-key-hash:shortBase64Hash",
		"android:apk-key-hash:AbCdEfGhIjKlMnOpQrStUvWxYz0123456789+/AbCdE",
		"android:apk-key-hash:AbCdEfGhIjKlMnOpQrStUvWxYz0123456789*_AbCdE",
		"android:apk-key-hash:AbCdEfGhIjKlMnOpQrStUvWxYz 123456789-_AbCdE",
		"ANDROID:apk-key-hash:" + validMixedCaseHash,
	} {
		if _, err := passkeys.LoadStaticSettings(t.Context(), configport.Values{
			"SERVER_ENV":          "prod",
			"WEBAUTHN_RP_ID":      "dokidoki.example",
			"WEBAUTHN_RP_ORIGINS": bad,
		}); err == nil {
			t.Fatalf("expected invalid android origin %q to be rejected", bad)
		}
	}
}
