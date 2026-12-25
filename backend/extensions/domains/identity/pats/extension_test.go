package pats_test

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
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/pats"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/pats/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/pats/internal/resolver"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/pats/internal/store"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
	"go.yaml.in/yaml/v3"
)

type captureSetups struct{ items []datastore.SchemaSpec }

func (c *captureSetups) AddSchema(p datastore.SchemaSpec) error {
	c.items = append(c.items, p)
	return nil
}

type captureSchemas struct{ items []runtimecfg.SchemaSpec }

func (c *captureSchemas) AddSchema(s runtimecfg.SchemaSpec) error {
	c.items = append(c.items, s)
	return nil
}

type captureUnits struct{ items []host.Unit }

func (c *captureUnits) Add(u host.Unit) error { c.items = append(c.items, u); return nil }

type capturePATResolvers struct{ items []access.PATResolver }

func (c *capturePATResolvers) AddPATResolver(r access.PATResolver) error {
	c.items = append(c.items, r)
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

type accountState struct{}

func (accountState) LookupAccessState(context.Context, string) (api.AccountAccessState, bool, error) {
	return api.AccountAccessState{UID: 42}, true, nil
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

func TestPATsExtensionRegistrationAndManifestParity(t *testing.T) {
	setups := &captureSetups{}
	if err := pats.RegisterSetup(pats.SetupInputs{Schemas: setups}); err != nil || len(setups.items) != 1 || setups.items[0].ID != "pats" {
		t.Fatalf("RegisterSetup: %+v err=%v", setups.items, err)
	}

	schemas := &captureSchemas{}
	if err := pats.RegisterSchema(pats.SchemaInputs{Schemas: schemas}); err != nil || len(schemas.items) != 1 || schemas.items[0].Namespace != "pats" {
		t.Fatalf("RegisterSchema: %+v err=%v", schemas.items, err)
	}

	stOut, err := pats.BindStore(pats.StoreInputs{})
	if err != nil || stOut.Store == nil {
		t.Fatalf("BindStore: %+v err=%v", stOut, err)
	}

	units := &captureUnits{}
	patResolvers := &capturePATResolvers{}
	err = pats.RegisterResolver(pats.ResolverInputs{
		Restrictions: accountState{},
		Units:        units,
		Store:        stOut.Store,
		PATResolvers: patResolvers,
	})
	if err != nil || len(patResolvers.items) != 1 || len(units.items) != 1 {
		t.Fatalf("RegisterResolver: resolvers=%d units=%d err=%v", len(patResolvers.items), len(units.items), err)
	}

	routes := &captureRoutes{}
	if err := pats.RegisterHTTP(pats.RouteInputs{
		Routes: routes,
		Store:  stOut.Store,
		Guard:  noopGuard{},
	}); err != nil {
		t.Fatalf("RegisterHTTP: %v", err)
	}

	exports := &captureExports{}
	if err := pats.RegisterExport(pats.ExportInputs{Store: stOut.Store, Sources: exports}); err != nil || len(exports.items) != 1 || exports.items[0].ID != "pats" {
		t.Fatalf("RegisterExport: %+v err=%v", exports.items, err)
	}

	cleanups := &captureCleanup{}
	if err := pats.RegisterCleanup(pats.CleanupInputs{Store: stOut.Store, Hooks: cleanups}); err != nil || len(cleanups.items) != 1 || cleanups.items[0].ID != "pats" {
		t.Fatalf("RegisterCleanup: %+v err=%v", cleanups.items, err)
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
	keys, err := expression.ValidateCatalog("pats", os.DirFS(localeDir))
	if err != nil {
		t.Fatalf("ValidateCatalog(pats): %v", err)
	}
	if len(keys) == 0 {
		t.Fatal("expected non-empty pats locale catalog")
	}
}

func TestPATRevocationAcrossResolvers(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.pats", store.Schema())
	primary, err := pats.BindStore(pats.StoreInputs{Store: ds})
	if err != nil {
		t.Fatal(err)
	}
	raw, prefix, hash, err := resolver.GenerateToken(nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	rec, err := primary.Store.CreateToken(ctx, api.CreateTokenInput{
		AccountID: "acct-42", UID: 42, TokenPrefix: prefix, TokenHash: hash, Scopes: []string{"videos:read"},
		ExpiresAt: now.Add(time.Hour).UnixMilli(), Now: now.UnixMilli(),
	})
	if err != nil {
		t.Fatal(err)
	}
	remote, err := pats.BindStore(pats.StoreInputs{Store: ds})
	if err != nil {
		t.Fatal(err)
	}
	sink := &capturePATResolvers{}
	if err := pats.RegisterResolver(pats.ResolverInputs{Store: remote.Store, Restrictions: accountState{}, PATResolvers: sink}); err != nil {
		t.Fatal(err)
	}
	resolve := sink.items[0]
	if p, ok, err := resolve(ctx, raw); err != nil || !ok || p.TokenID != rec.TokenID || !p.HasScope("videos:read") {
		t.Fatalf("before revocation p=%+v ok=%t err=%v", p, ok, err)
	}
	if _, err := primary.Store.RevokeToken(ctx, rec.AccountID, rec.TokenID, now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := resolve(ctx, raw); err != nil || ok {
		t.Fatalf("revoked ok=%t err=%v", ok, err)
	}
}

type captureRevocations struct {
	items []access.CredentialRevocationHook
}

func (c *captureRevocations) AddCredentialRevocationHook(h access.CredentialRevocationHook) error {
	c.items = append(c.items, h)
	return nil
}

type stubPATRuntimeCfg struct {
	raw string
}

func (s *stubPATRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != "pats" || s.raw == "" {
		return nil, 0, false, nil
	}
	return []byte(s.raw), 1, true, nil
}

func TestPATRevocationHookPolicies(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.pats", store.Schema())
	stOut, err := pats.BindStore(pats.StoreInputs{Store: ds})
	if err != nil {
		t.Fatal(err)
	}
	cfg := &stubPATRuntimeCfg{}
	revSink := &captureRevocations{}
	if err := pats.RegisterRevocation(pats.RevocationInputs{
		Store:      stOut.Store,
		RuntimeCfg: cfg,
		Hooks:      revSink,
	}); err != nil || len(revSink.items) != 1 {
		t.Fatalf("RegisterRevocation: items=%d err=%v", len(revSink.items), err)
	}
	hook := revSink.items[0]

	createTok := func(acct string) string {
		t.Helper()
		_, prefix, hash, err := resolver.GenerateToken(nil)
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now().UnixMilli()
		rec, err := stOut.Store.CreateToken(ctx, api.CreateTokenInput{
			AccountID: acct, UID: 1, TokenPrefix: prefix, TokenHash: hash,
			Scopes: []string{"videos:read"}, ExpiresAt: now + 3600_000, Now: now,
		})
		if err != nil {
			t.Fatal(err)
		}
		return rec.TokenID
	}

	// 1. Default tempBanPolicy ("suspend") keeps PAT intact on temp_ban.
	createTok("acct-temp-suspend")
	if err := hook.RevokeAccountCredentials(ctx, "acct-temp-suspend", access.RevokeReasonTempBan, 2000); err != nil {
		t.Fatal(err)
	}
	toks, err := stOut.Store.ListByAccount(ctx, "acct-temp-suspend")
	if err != nil || len(toks) != 1 || toks[0].RevokedAt != nil {
		t.Fatalf("expected temp_ban under suspend policy to preserve PAT, got %+v err=%v", toks, err)
	}

	// 2. Hot-reloading tempBanPolicy="revoke" revokes PAT on temp_ban.
	cfg.raw = `{"tempBanPolicy":"revoke"}`
	if err := hook.RevokeAccountCredentials(ctx, "acct-temp-suspend", access.RevokeReasonTempBan, 3000); err != nil {
		t.Fatal(err)
	}
	toks, err = stOut.Store.ListByAccount(ctx, "acct-temp-suspend")
	if err != nil || len(toks) != 1 || toks[0].RevokedAt == nil || *toks[0].RevokedAt != 3000 {
		t.Fatalf("expected temp_ban under revoke policy to revoke PAT, got %+v err=%v", toks, err)
	}

	// 3. Hard security invariants always revoke even when tempBanPolicy="suspend".
	cfg.raw = `{"tempBanPolicy":"suspend"}`
	for _, reason := range []string{
		access.RevokeReasonLogoutAll,
		access.RevokeReasonPasswordChange,
		access.RevokeReasonPasswordReset,
		access.RevokeReasonPermanentBan,
	} {
		acct := "acct-" + reason
		createTok(acct)
		if err := hook.RevokeAccountCredentials(ctx, acct, reason, 4000); err != nil {
			t.Fatalf("reason %s: %v", reason, err)
		}
		got, err := stOut.Store.ListByAccount(ctx, acct)
		if err != nil || len(got) != 1 || got[0].RevokedAt == nil {
			t.Fatalf("reason %s failed to revoke PAT: %+v err=%v", reason, got, err)
		}
	}
}
