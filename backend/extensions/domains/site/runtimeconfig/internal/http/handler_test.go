package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/runtimeconfig/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/site/runtimeconfig/internal/http"
)

type stubGuard struct {
	principal access.Principal
}

func (g stubGuard) Optional(fn func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, &g.principal) }
}

func (g stubGuard) RequirePermission(_ string, fn func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, g.principal) }
}

func (g stubGuard) RequireBearerOnly(_ string, fn func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, g.principal) }
}

type stubResponder struct{}

func (stubResponder) Decode(w http.ResponseWriter, r *http.Request, out any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}
func (stubResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	writeJSON(w, http.StatusOK, map[string]any{"data": data})
}
func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	writeJSON(w, http.StatusCreated, map[string]any{"data": data})
}
func (stubResponder) Accepted(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	writeJSON(w, http.StatusAccepted, map[string]any{"data": data})
}
func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	if spec.RetryAfter > 0 {
		w.Header().Set("Retry-After", "5")
	}
	writeJSON(w, spec.Status, map[string]any{"error": map[string]any{"code": spec.Code, "message": spec.Message, "details": spec.Details}})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

type muxRoutes struct{ mux *chi.Mux }

func (m *muxRoutes) AddRoute(rt transport.Route) error {
	m.mux.Method(rt.Method, rt.Path, rt.Handle)
	return nil
}

type stubAdmin struct {
	schemas map[string]runtimecfg.SchemaSpec
	records map[string]runtimecfg.NamespaceRecord
	flags   map[string]runtimecfg.FeatureFlag
	status  runtimecfg.ClusterStatus
	lockKey string
}

func (a *stubAdmin) GetRaw(context.Context, string) ([]byte, int64, bool, error) {
	return nil, 0, false, nil
}
func (a *stubAdmin) SubscribeNamespace(string) runtimecfg.RawSnapshot { return nil }
func (a *stubAdmin) Evaluate(_ context.Context, key string, _ runtimecfg.FlagSubject) (runtimecfg.FlagResult, error) {
	f, ok := a.flags[key]
	if !ok {
		return runtimecfg.FlagResult{Key: key, Enabled: false, Reason: "not_found"}, nil
	}
	return runtimecfg.FlagResult{Key: key, Enabled: f.Enabled && !f.KillSwitch, KillSwitched: f.KillSwitch, Reason: "ok"}, nil
}
func (a *stubAdmin) ListSchemas() []runtimecfg.SchemaSpec {
	out := make([]runtimecfg.SchemaSpec, 0, len(a.schemas))
	for _, s := range a.schemas {
		out = append(out, s)
	}
	return out
}
func (a *stubAdmin) LookupSchema(ns string) (runtimecfg.SchemaSpec, bool) {
	s, ok := a.schemas[ns]
	return s, ok
}
func (a *stubAdmin) ClusterStatus() runtimecfg.ClusterStatus { return a.status }
func (a *stubAdmin) Reload(context.Context) (runtimecfg.ClusterStatus, error) {
	a.status.AppliedSeq++
	return a.status, nil
}
func (a *stubAdmin) GetNamespace(_ context.Context, ns string) (runtimecfg.NamespaceRecord, bool, error) {
	rec, ok := a.records[ns]
	return rec, ok, nil
}
func (a *stubAdmin) PutNamespace(_ context.Context, ns string, values map[string]any, opts runtimecfg.PutNamespaceOptions) (runtimecfg.NamespaceRecord, error) {
	if a.lockKey != "" {
		if _, locked := values[a.lockKey]; locked {
			return runtimecfg.NamespaceRecord{}, runtimecfg.ErrFieldLockedLocal
		}
	}
	cur := a.records[ns]
	if opts.ExpectedVersion != nil && *opts.ExpectedVersion != cur.Version {
		return runtimecfg.NamespaceRecord{}, runtimecfg.ErrVersionConflict
	}
	cur.Namespace = ns
	cur.Version++
	cur.Values = runtimecfg.CloneValues(values)
	cur.UpdatedBy = opts.ActorAccountID
	cur.ChangeNote = opts.ChangeNote
	cur.UpdatedAtMilli = 1700000000000
	a.records[ns] = cur
	a.status.AppliedSeq++
	return cur, nil
}
func (a *stubAdmin) ListNamespaceRevisions(context.Context, string, int, int) ([]runtimecfg.NamespaceRevision, int64, error) {
	return nil, 0, nil
}
func (a *stubAdmin) RollbackNamespace(_ context.Context, ns string, target int64, actor, note string) (runtimecfg.NamespaceRecord, error) {
	if target > 1 {
		return runtimecfg.NamespaceRecord{}, runtimecfg.ErrRevisionNotFound
	}
	rec := a.records[ns]
	rec.Version++
	rec.UpdatedBy = actor
	rec.ChangeNote = note
	a.records[ns] = rec
	return rec, nil
}
func (a *stubAdmin) ListFlags(context.Context, int, int) ([]runtimecfg.FeatureFlag, int64, error) {
	return nil, 0, nil
}
func (a *stubAdmin) GetFlag(_ context.Context, key string) (runtimecfg.FeatureFlag, bool, error) {
	f, ok := a.flags[key]
	return f, ok, nil
}
func (a *stubAdmin) CreateFlag(_ context.Context, in runtimecfg.CreateFlagInput) (runtimecfg.FeatureFlag, error) {
	if _, exists := a.flags[in.Key]; exists {
		return runtimecfg.FeatureFlag{}, runtimecfg.ErrAlreadyExists
	}
	f := runtimecfg.FeatureFlag{Key: in.Key, Enabled: in.Enabled, KillSwitch: in.KillSwitch, Version: 1, CreatedAtMilli: 1700000000000, UpdatedAtMilli: 1700000000000}
	a.flags[in.Key] = f
	return f, nil
}
func (a *stubAdmin) UpdateFlag(_ context.Context, key string, in runtimecfg.PatchFlagInput) (runtimecfg.FeatureFlag, error) {
	f, ok := a.flags[key]
	if !ok {
		return runtimecfg.FeatureFlag{}, runtimecfg.ErrNotFound
	}
	if in.Enabled != nil {
		f.Enabled = *in.Enabled
	}
	f.Version++
	a.flags[key] = f
	return f, nil
}
func (a *stubAdmin) DeleteFlag(_ context.Context, key, _, _ string) error {
	if _, ok := a.flags[key]; !ok {
		return runtimecfg.ErrNotFound
	}
	delete(a.flags, key)
	return nil
}
func (a *stubAdmin) SetKillSwitch(_ context.Context, key string, active bool, _, _ string) (runtimecfg.FeatureFlag, error) {
	f, ok := a.flags[key]
	if !ok {
		return runtimecfg.FeatureFlag{}, runtimecfg.ErrNotFound
	}
	f.KillSwitch = active
	f.Version++
	a.flags[key] = f
	return f, nil
}

func TestConsoleHTTPFacadeTopologyReloadCASAndLocalLock(t *testing.T) {
	admin := &stubAdmin{
		schemas: map[string]runtimecfg.SchemaSpec{
			"security.headers": api.DefaultSecurityHeadersSchema(),
		},
		records: map[string]runtimecfg.NamespaceRecord{},
		flags:   map[string]runtimecfg.FeatureFlag{},
		status:  runtimecfg.ClusterStatus{AppliedSeq: 3, StoreID: "control_sqlite", Driver: "sqlite"},
		lockKey: "hsts",
	}
	router := storageport.NewRouter(storageport.Topology{
		ClusterMode: storageport.ClusterSingleNode,
		Stores: map[string]storageport.Endpoint{
			"control_sqlite": {
				ID: "control_sqlite", Driver: "sqlite", Kind: storageport.KindRelational,
				Locality: storageport.LocalityEmbeddedLocal, Path: "./data/control.db",
			},
			"main_mongo": {
				ID: "main_mongo", Driver: "mongodb", Kind: storageport.KindDocument,
				Locality: storageport.LocalityNetworkShared, URI: "mongodb://user:supersecret@db.internal:27017/app",
				Database: "dokidoki", Password: "secret-password",
			},
		},
		Bindings: storageport.Bindings{Config: "control_sqlite", Default: "main_mongo"},
	})

	mux := chi.NewRouter()
	h := httpapi.Handlers{
		Admin:     admin,
		Topology:  router,
		Guard:     stubGuard{principal: access.Principal{AccountID: "admin-1", UID: 1}},
		Responder: stubResponder{},
	}
	if err := h.Register(&muxRoutes{mux: mux}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	// 1. GET /topology redacts credentials and reports cluster status.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/runtime-config/topology", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET topology status = %d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "supersecret") || strings.Contains(rec.Body.String(), "secret-password") {
		t.Fatalf("topology endpoint leaked credentials: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"storeId":"control_sqlite"`) {
		t.Fatalf("topology endpoint missing cluster status: %s", rec.Body.String())
	}

	// 2. POST /reload advances appliedSeq.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/runtime-config/reload", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"appliedSeq":4`) {
		t.Fatalf("POST reload = %d %s", rec.Code, rec.Body.String())
	}

	// 3. PUT with local-locked field returns 409 runtimeconfig.field_locked_local.
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/runtime-config/security.headers", bytes.NewBufferString(`{"values":{"hsts":"max-age=1"}}`))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "runtimeconfig.field_locked_local") {
		t.Fatalf("locked field PUT = %d %s", rec.Code, rec.Body.String())
	}

	// 4. PUT succeeds, then stale expectedVersion returns 409 runtimeconfig.version_conflict.
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/runtime-config/security.headers", bytes.NewBufferString(`{"expectedVersion":0,"values":{"frameOptions":"SAMEORIGIN"}}`))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"version":1`) {
		t.Fatalf("valid PUT = %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/runtime-config/security.headers", bytes.NewBufferString(`{"expectedVersion":0,"values":{"frameOptions":"DENY"}}`))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "runtimeconfig.version_conflict") {
		t.Fatalf("stale CAS PUT = %d %s", rec.Code, rec.Body.String())
	}

	// 5. Feature flag create -> kill-switch -> evaluate.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/feature-flags", bytes.NewBufferString(`{"key":"beta.console","enabled":true}`))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST flag = %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/feature-flags/beta.console/kill-switch", bytes.NewBufferString(`{"active":true,"reason":"incident"}`))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"killSwitch":true`) {
		t.Fatalf("kill-switch = %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/feature-flags/evaluate?keys=beta.console", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"killSwitched":true`) {
		t.Fatalf("evaluate = %d %s", rec.Code, rec.Body.String())
	}
}

type bearerEnforcingGuard struct {
	principal access.Principal
}

func (g bearerEnforcingGuard) Optional(fn func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, &g.principal) }
}

func (g bearerEnforcingGuard) RequirePermission(_ string, fn func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, g.principal) }
}

func (g bearerEnforcingGuard) RequireBearerOnly(_ string, fn func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
		if !strings.HasPrefix(authHeader, "Bearer ") || strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer ")) == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"error": map[string]any{"code": "auth.bearer_required", "message": "Bearer token required"},
			})
			return
		}
		fn(w, r, g.principal)
	}
}

func TestHighRiskInfrastructureAndConfigRoutesRequireBearerOnly(t *testing.T) {
	admin := &stubAdmin{
		schemas: map[string]runtimecfg.SchemaSpec{
			"security.headers": api.DefaultSecurityHeadersSchema(),
		},
		records: map[string]runtimecfg.NamespaceRecord{
			"security.headers": {Namespace: "security.headers", Version: 1, Values: map[string]any{"frameOptions": "SAMEORIGIN"}},
		},
		flags:  map[string]runtimecfg.FeatureFlag{},
		status: runtimecfg.ClusterStatus{AppliedSeq: 1, StoreID: "control_local", Driver: "sqlite"},
	}
	mgr := newFakeStorageManager(storageport.ClusterSingleNode)
	mux := chi.NewRouter()
	h := httpapi.Handlers{
		Admin:     admin,
		Manager:   mgr,
		Guard:     bearerEnforcingGuard{principal: access.Principal{AccountID: "01940010-1a2b-7000-8000-000000000001", UID: 1}},
		Responder: stubResponder{},
	}
	if err := h.Register(&muxRoutes{mux: mux}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	bearerOnlyRoutes := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/v1/admin/runtime-config/stores/probe", `{"driver":"postgresql","uri":"postgres://pg:5432/db"}`},
		{http.MethodPut, "/api/v1/admin/runtime-config/stores/pg_new", `{"endpoint":{"driver":"postgresql","uri":"postgres://pg:5432/db"}}`},
		{http.MethodDelete, "/api/v1/admin/runtime-config/stores/pg_new", ""},
		{http.MethodPost, "/api/v1/admin/runtime-config/stores/main_mongo/cordon", `{"cordoned":true}`},
		{http.MethodPut, "/api/v1/admin/runtime-config/pools/pool_main", `{"pool":{"id":"pool_main","kind":"document","primary":"main_mongo"}}`},
		{http.MethodDelete, "/api/v1/admin/runtime-config/pools/pool_main", ""},
		{http.MethodPut, "/api/v1/admin/runtime-config/bindings", `{"bindings":{"config":"control_local","default":"main_mongo"}}`},
		{http.MethodPost, "/api/v1/admin/runtime-config/migrations", `{"scopeKind":"extension","target":"domains.accounts","targetStoreId":"pg_target","copyOnly":true}`},
		{http.MethodPost, "/api/v1/admin/runtime-config/migrations/mig_0001/control", `{"action":"pause"}`},
		{http.MethodPut, "/api/v1/admin/runtime-config/backups/policy", `{"policy":{"enabled":true,"cronSchedule":"0 3 * * *","includeBlobs":false,"verifyAfterBackup":true,"retainCount":7,"preUpdateHook":true}}`},
		{http.MethodPost, "/api/v1/admin/runtime-config/backups", `{"label":"manual"}`},
		{http.MethodPut, "/api/v1/admin/runtime-config/security.headers", `{"values":{"frameOptions":"DENY"}}`},
		{http.MethodPost, "/api/v1/admin/runtime-config/security.headers/rollback", `{"targetVersion":1}`},
	}

	for _, tc := range bearerOnlyRoutes {
		// Cookie-only request without Authorization: Bearer must be rejected by RequireBearerOnly.
		cookieReq := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
		cookieReq.Header.Set("Cookie", "dokidoki_session=cookie-token")
		if tc.body != "" {
			cookieReq.Header.Set("Content-Type", "application/json")
		}
		cookieRec := httptest.NewRecorder()
		mux.ServeHTTP(cookieRec, cookieReq)
		if cookieRec.Code != http.StatusUnauthorized || !strings.Contains(cookieRec.Body.String(), "auth.bearer_required") {
			t.Fatalf("%s %s allowed non-Bearer request: status=%d body=%s", tc.method, tc.path, cookieRec.Code, cookieRec.Body.String())
		}

		// Request with Authorization: Bearer passes the guard and reaches the handler.
		bearerReq := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
		bearerReq.Header.Set("Authorization", "Bearer session-bearer-token")
		if tc.body != "" {
			bearerReq.Header.Set("Content-Type", "application/json")
		}
		bearerRec := httptest.NewRecorder()
		mux.ServeHTTP(bearerRec, bearerReq)
		if bearerRec.Code == http.StatusUnauthorized {
			t.Fatalf("%s %s rejected valid Bearer request: status=%d body=%s", tc.method, tc.path, bearerRec.Code, bearerRec.Body.String())
		}
	}
}
