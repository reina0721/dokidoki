package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/runtimeconfig/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/site/runtimeconfig/internal/http"
)

type recordingAudit struct {
	events []audit.Event
}

func (a *recordingAudit) Record(_ context.Context, ev audit.Event) error {
	a.events = append(a.events, ev)
	return nil
}

func (a *recordingAudit) last() (audit.Event, bool) {
	if len(a.events) == 0 {
		return audit.Event{}, false
	}
	return a.events[len(a.events)-1], true
}

type denyAdmission struct {
	retryAfter time.Duration
}

func (d denyAdmission) Begin(context.Context, admission.Class, admission.Subject) (func(), bool) {
	return nil, false
}

func (d denyAdmission) AllowOrigin(context.Context, admission.Class) bool {
	return true
}

func (d denyAdmission) BeginDecision(context.Context, admission.Class, admission.Subject) admission.Decision {
	return admission.Decision{Allowed: false, RetryAfter: d.retryAfter}
}

type fakeStorageManager struct {
	topology        storageport.Topology
	bootstrapID     string
	slots           []storageport.SlotStatus
	nonEmptySources map[string]bool
	migrations      map[string]storageport.MigrationStatus
	activeScopes    map[string]bool
	probeFn         func(ctx context.Context, ep storageport.Endpoint) storageport.ProbeResult
	probeCalled     int
	lastListLimit   int
	nextMigSeq      int
}

func newFakeStorageManager(mode storageport.ClusterMode) *fakeStorageManager {
	if mode == "" {
		mode = storageport.ClusterSingleNode
	}
	top := storageport.Topology{
		Version:     1,
		ClusterMode: mode,
		Stores: map[string]storageport.Endpoint{
			"control_local": {
				ID:       "control_local",
				Driver:   "sqlite",
				Kind:     storageport.KindRelational,
				Locality: storageport.LocalityEmbeddedLocal,
				Path:     "./data/control.db",
			},
			"main_mongo": {
				ID:       "main_mongo",
				Driver:   "mongodb",
				Kind:     storageport.KindDocument,
				Locality: storageport.LocalityNetworkShared,
				URI:      "mongodb://admin:TopSecretMongo@mongo.internal:27017/dokidoki?authSource=admin",
				Database: "dokidoki",
				Password: "TopSecretMongo",
				Options: map[string]string{
					"replicaSet": "rs0",
					"apiToken":   "tok-secret-999",
				},
			},
			"pg_target": {
				ID:       "pg_target",
				Driver:   "postgresql",
				Kind:     storageport.KindRelational,
				Locality: storageport.LocalityNetworkShared,
				URI:      "postgres://app:PgSecret77@pg.internal:5432/dokidoki",
				Database: "dokidoki",
				Password: "PgSecret77",
			},
		},
		Bindings: storageport.Bindings{
			Config:  "control_local",
			Default: "main_mongo",
			Groups:  map[string]string{},
			Extensions: map[string]string{
				"domains.accounts": "main_mongo",
			},
		},
	}
	if mode == storageport.ClusterStatelessHA {
		top.Stores["control_local"] = storageport.Endpoint{
			ID:       "control_local",
			Driver:   "postgresql",
			Kind:     storageport.KindRelational,
			Locality: storageport.LocalityNetworkShared,
			URI:      "postgres://ctrl:CtrlSecret@pg-ctrl.internal:5432/control",
			Database: "control",
			Password: "CtrlSecret",
		}
	}
	return &fakeStorageManager{
		topology:    top,
		bootstrapID: "control_local",
		slots: []storageport.SlotStatus{
			{
				Slot:                "datastore",
				Scope:               "default",
				StoreID:             "main_mongo",
				Driver:              "mongodb",
				ActiveGeneration:    2,
				DrainingGenerations: 0,
				LastSwapAt:          1765160400000,
			},
		},
		nonEmptySources: map[string]bool{
			"main_mongo": true,
		},
		migrations:   map[string]storageport.MigrationStatus{},
		activeScopes: map[string]bool{},
	}
}

func (m *fakeStorageManager) ClusterMode() storageport.ClusterMode {
	return m.topology.ClusterMode
}

func (m *fakeStorageManager) Snapshot() storageport.Topology {
	return m.topology.Clone()
}

func (m *fakeStorageManager) Subscribe(func(storageport.Topology)) func() {
	return func() {}
}

func (m *fakeStorageManager) ResolveRole(role string) (storageport.Endpoint, bool) {
	return m.topology.ResolveRole(role)
}

func (m *fakeStorageManager) ResolveExtension(manifestID, group string, supported ...storageport.EngineKind) (storageport.Endpoint, error) {
	return m.topology.ResolveExtension(manifestID, group, supported...)
}

func (m *fakeStorageManager) StoresByKind(kind storageport.EngineKind) []storageport.Endpoint {
	return m.topology.StoresByKind(kind)
}

func (m *fakeStorageManager) RedactedView() storageport.TopologyView {
	return m.topology.RedactedView()
}

func (m *fakeStorageManager) SlotStatuses() []storageport.SlotStatus {
	return slices.Clone(m.slots)
}

func (m *fakeStorageManager) ProbeEndpoint(ctx context.Context, ep storageport.Endpoint) storageport.ProbeResult {
	m.probeCalled++
	if m.probeFn != nil {
		return m.probeFn(ctx, ep)
	}
	return storageport.ProbeResult{
		StoreID:   ep.ID,
		Driver:    ep.Driver,
		Kind:      ep.Kind,
		Reachable: true,
		LatencyMs: 7,
		Details:   map[string]string{"serverVersion": "16.4"},
	}
}

func (m *fakeStorageManager) classifyEndpoint(ep storageport.Endpoint) (storageport.Endpoint, error) {
	out := ep.Clone()
	switch strings.ToLower(out.Driver) {
	case "sqlite":
		if out.Kind == "" {
			out.Kind = storageport.KindRelational
		}
		if out.Locality == "" {
			out.Locality = storageport.LocalityEmbeddedLocal
		}
	case "postgresql":
		if out.Kind == "" {
			out.Kind = storageport.KindRelational
		}
		if out.Locality == "" {
			out.Locality = storageport.LocalityNetworkShared
		}
	case "mongodb":
		if out.Kind == "" {
			out.Kind = storageport.KindDocument
		}
		if out.Locality == "" {
			out.Locality = storageport.LocalityNetworkShared
		}
	case "redis":
		if out.Kind == "" {
			out.Kind = storageport.KindEphemeral
		}
		if out.Locality == "" {
			out.Locality = storageport.LocalityNetworkShared
		}
	default:
		if out.Kind == "" || out.Locality == "" {
			return storageport.Endpoint{}, storageport.ErrInvalidStorageState
		}
	}
	return out, nil
}

func (m *fakeStorageManager) UpsertEndpoint(_ context.Context, ep storageport.Endpoint, expectedVersion *int64, _, _ string) (storageport.TopologyView, error) {
	if ep.ID == m.bootstrapID {
		return storageport.TopologyView{}, storageport.ErrBootstrapStoreLock
	}
	if expectedVersion != nil && *expectedVersion != m.topology.Version {
		return storageport.TopologyView{}, runtimecfg.ErrVersionConflict
	}
	classified, err := m.classifyEndpoint(ep)
	if err != nil {
		return storageport.TopologyView{}, err
	}
	if m.topology.ClusterMode == storageport.ClusterStatelessHA && classified.Locality == storageport.LocalityEmbeddedLocal {
		return storageport.TopologyView{}, storageport.ErrClusterLocalStore
	}
	next := m.topology.Clone()
	next.Stores[classified.ID] = classified
	if err := next.Validate(); err != nil {
		return storageport.TopologyView{}, err
	}
	next.Version++
	m.topology = next
	return m.topology.RedactedView(), nil
}

func (m *fakeStorageManager) DeleteEndpoint(_ context.Context, storeID string, expectedVersion *int64, _, _ string) (storageport.TopologyView, error) {
	if storeID == m.bootstrapID {
		return storageport.TopologyView{}, storageport.ErrBootstrapStoreLock
	}
	if expectedVersion != nil && *expectedVersion != m.topology.Version {
		return storageport.TopologyView{}, runtimecfg.ErrVersionConflict
	}
	if _, ok := m.topology.Stores[storeID]; !ok {
		return storageport.TopologyView{}, storageport.ErrStoreNotFound
	}
	refs := m.topology.ReferencedStoreIDs()
	if len(refs[storeID]) > 0 {
		return storageport.TopologyView{}, storageport.ErrStoreInUse
	}
	next := m.topology.Clone()
	delete(next.Stores, storeID)
	next.Version++
	m.topology = next
	return m.topology.RedactedView(), nil
}

func (m *fakeStorageManager) UpdateBindings(_ context.Context, bindings storageport.Bindings, forceNonEmpty bool, expectedVersion *int64, _, _ string) (storageport.TopologyView, error) {
	if bindings.Config != m.bootstrapID {
		return storageport.TopologyView{}, storageport.ErrBootstrapStoreLock
	}
	if expectedVersion != nil && *expectedVersion != m.topology.Version {
		return storageport.TopologyView{}, runtimecfg.ErrVersionConflict
	}
	next := m.topology.Clone()
	next.Bindings = bindings.Clone()
	if err := next.Validate(); err != nil {
		return storageport.TopologyView{}, err
	}
	if !forceNonEmpty && m.topology.Bindings.Default != "" && bindings.Default != m.topology.Bindings.Default && m.nonEmptySources[m.topology.Bindings.Default] {
		return storageport.TopologyView{}, storageport.ErrMigrationRequired
	}
	next.Version++
	m.topology = next
	return m.topology.RedactedView(), nil
}

func (m *fakeStorageManager) StartMigration(_ context.Context, req storageport.MigrationRequest, actor string) (storageport.MigrationStatus, error) {
	targetEP, ok := m.topology.Stores[req.TargetStoreID]
	if !ok {
		return storageport.MigrationStatus{}, storageport.ErrStoreNotFound
	}
	if m.topology.ClusterMode == storageport.ClusterStatelessHA && targetEP.Locality == storageport.LocalityEmbeddedLocal {
		return storageport.MigrationStatus{}, storageport.ErrClusterLocalStore
	}
	if req.ScopeKind == "role" && req.Target == storageport.RoleConfig {
		return storageport.MigrationStatus{}, storageport.ErrBootstrapStoreLock
	}
	if req.ScopeKind == "role" && req.Target == "invalid_role" {
		return storageport.MigrationStatus{}, storageport.ErrInvalidStorageState
	}
	scopeKey := req.ScopeKind + ":" + req.Target
	if m.activeScopes[scopeKey] {
		return storageport.MigrationStatus{}, storageport.ErrMigrationConflict
	}
	m.nextMigSeq++
	id := fmt.Sprintf("mig_%04d", m.nextMigSeq)
	st := storageport.MigrationStatus{
		ID:                   id,
		ScopeKind:            req.ScopeKind,
		Target:               req.Target,
		SourceStoreID:        m.topology.Bindings.Default,
		TargetStoreID:        req.TargetStoreID,
		CopyOnly:             req.CopyOnly,
		State:                "completed",
		TotalCollections:     4,
		CompletedCollections: 4,
		CopiedDocuments:      250,
		VerifiedChecksum:     "sha256:abcdef123456",
		ActorAccountID:       actor,
		StartedAt:            1765160400000,
		UpdatedAt:            1765160405000,
		CompletedAt:          1765160405000,
	}
	m.migrations[id] = st
	return st, nil
}

func (m *fakeStorageManager) GetMigration(_ context.Context, id string) (storageport.MigrationStatus, bool, error) {
	st, ok := m.migrations[id]
	if !ok {
		return storageport.MigrationStatus{}, false, storageport.ErrMigrationNotFound
	}
	return st, true, nil
}

func (m *fakeStorageManager) ListMigrations(_ context.Context, limit int) ([]storageport.MigrationStatus, error) {
	m.lastListLimit = limit
	out := make([]storageport.MigrationStatus, 0, len(m.migrations))
	for _, st := range m.migrations {
		out = append(out, st)
	}
	slices.SortFunc(out, func(a, b storageport.MigrationStatus) int {
		return strings.Compare(a.ID, b.ID)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func newInfraTestServer(t *testing.T, mgr storageport.Manager, topo storageport.Router, adm admission.Policy) (*chi.Mux, *recordingAudit) {
	t.Helper()
	admin := &stubAdmin{
		schemas: map[string]runtimecfg.SchemaSpec{
			"security.headers": api.DefaultSecurityHeadersSchema(),
			"system.topology":  {Namespace: "system.topology"},
		},
		records: map[string]runtimecfg.NamespaceRecord{},
		flags:   map[string]runtimecfg.FeatureFlag{},
		status:  runtimecfg.ClusterStatus{AppliedSeq: 9, StoreID: "control_local", Driver: "sqlite"},
	}
	aud := &recordingAudit{}
	mux := chi.NewRouter()
	h := httpapi.Handlers{
		Admin:     admin,
		Topology:  topo,
		Manager:   mgr,
		Guard:     stubGuard{principal: access.Principal{AccountID: "01940010-1a2b-7000-8000-000000000001", UID: 1}},
		Responder: stubResponder{},
		Audit:     aud,
		Admission: adm,
	}
	if err := h.Register(&muxRoutes{mux: mux}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	return mux, aud
}

func doInfraReq(mux http.Handler, method, target, body string) *httptest.ResponseRecorder {
	var reader *bytes.Buffer
	if body != "" {
		reader = bytes.NewBufferString(body)
	} else {
		reader = &bytes.Buffer{}
	}
	req := httptest.NewRequest(method, target, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestInfrastructureTopologyRichViewAndFallback(t *testing.T) {
	mgr := newFakeStorageManager(storageport.ClusterSingleNode)
	mux, _ := newInfraTestServer(t, mgr, nil, nil)

	rec := doInfraReq(mux, http.MethodGet, "/api/v1/admin/runtime-config/topology", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /topology = %d body=%s", rec.Code, rec.Body.String())
	}
	bodyStr := rec.Body.String()
	for _, secret := range []string{"TopSecretMongo", "PgSecret77", "tok-secret-999"} {
		if strings.Contains(bodyStr, secret) {
			t.Fatalf("GET /topology leaked secret %q: %s", secret, bodyStr)
		}
	}
	var env struct {
		Data struct {
			Topology storageport.TopologyView `json:"topology"`
			Cluster  runtimecfg.ClusterStatus `json:"cluster"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode topology response: %v", err)
	}
	if env.Data.Topology.Version != 1 {
		t.Fatalf("topology.version = %d, want 1", env.Data.Topology.Version)
	}
	if len(env.Data.Topology.Slots) != 1 || env.Data.Topology.Slots[0].ActiveGeneration != 2 {
		t.Fatalf("expected live slots from Manager, got %+v", env.Data.Topology.Slots)
	}
	foundMain := false
	for _, st := range env.Data.Topology.Stores {
		if st.ID == "main_mongo" {
			foundMain = true
			if !st.HasSecret {
				t.Fatalf("expected main_mongo hasSecret=true")
			}
			if !slices.Contains(st.UsedBy, "default") || !slices.Contains(st.UsedBy, "extensions.domains.accounts") {
				t.Fatalf("unexpected main_mongo usedBy=%v", st.UsedBy)
			}
			if st.Options["apiToken"] != "********" {
				t.Fatalf("expected secret option masked, got %q", st.Options["apiToken"])
			}
		}
	}
	if !foundMain {
		t.Fatalf("main_mongo missing from topology stores: %+v", env.Data.Topology.Stores)
	}

	// Fallback to storage.topology when Manager is nil, and 503 on all 7 dynamic routes.
	fallbackRouter := storageport.NewRouter(mgr.Snapshot())
	muxNoMgr, _ := newInfraTestServer(t, nil, fallbackRouter, nil)

	rec = doInfraReq(muxNoMgr, http.MethodGet, "/api/v1/admin/runtime-config/topology", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"main_mongo"`) {
		t.Fatalf("GET /topology fallback = %d body=%s", rec.Code, rec.Body.String())
	}

	unavailableCases := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/v1/admin/runtime-config/stores/probe", `{"driver":"postgresql","uri":"postgres://pg:5432/db"}`},
		{http.MethodPut, "/api/v1/admin/runtime-config/stores/pg_new", `{"endpoint":{"driver":"postgresql","uri":"postgres://pg:5432/db"}}`},
		{http.MethodDelete, "/api/v1/admin/runtime-config/stores/pg_target", ""},
		{http.MethodPut, "/api/v1/admin/runtime-config/bindings", `{"bindings":{"config":"control_local"}}`},
		{http.MethodPost, "/api/v1/admin/runtime-config/migrations", `{"scopeKind":"role","target":"default","targetStoreId":"pg_target"}`},
		{http.MethodGet, "/api/v1/admin/runtime-config/migrations", ""},
		{http.MethodGet, "/api/v1/admin/runtime-config/migrations/mig_0001", ""},
	}
	for _, tc := range unavailableCases {
		res := doInfraReq(muxNoMgr, tc.method, tc.path, tc.body)
		if res.Code != http.StatusServiceUnavailable || !strings.Contains(res.Body.String(), "runtimeconfig.infrastructure_manager_unavailable") {
			t.Fatalf("%s %s without Manager = %d body=%s", tc.method, tc.path, res.Code, res.Body.String())
		}
	}
}

func TestInfrastructureProbeValidationAdmissionAndCredentialRedaction(t *testing.T) {
	mgr := newFakeStorageManager(storageport.ClusterSingleNode)
	mgr.probeFn = func(_ context.Context, ep storageport.Endpoint) storageport.ProbeResult {
		return storageport.ProbeResult{
			StoreID:   ep.ID,
			Driver:    ep.Driver,
			Kind:      storageport.KindRelational,
			Reachable: false,
			LatencyMs: 12,
			Error:     "dial failed for postgres://dbadmin:UltraSecret42!@pg.internal:5432/app password=UltraSecret42! tlsKey=PRIVATE-KEY-BODY",
			Details: map[string]string{
				"endpointUri": "postgres://dbadmin:UltraSecret42!@pg.internal:5432/app",
				"clientToken": "secret-token-value",
				"host":        "pg.internal",
			},
		}
	}
	mux, _ := newInfraTestServer(t, mgr, nil, nil)

	// Valid probe scrubs all credentials from error and details.
	rec := doInfraReq(mux, http.MethodPost, "/api/v1/admin/runtime-config/stores/probe", `{
		"driver": "postgresql",
		"uri": "postgres://dbadmin:UltraSecret42!@pg.internal:5432/app?sslmode=require",
		"username": "dbadmin",
		"password": "UltraSecret42!",
		"tlsKey": "PRIVATE-KEY-BODY",
		"timeout": "3s",
		"options": {"clientToken": "secret-token-value"}
	}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /stores/probe = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, leaked := range []string{"UltraSecret42!", "PRIVATE-KEY-BODY", "secret-token-value", "dbadmin:"} {
		if strings.Contains(body, leaked) {
			t.Fatalf("POST /stores/probe leaked %q in response: %s", leaked, body)
		}
	}
	if !strings.Contains(body, `"host":"pg.internal"`) || !strings.Contains(body, `"clientToken":"********"`) {
		t.Fatalf("POST /stores/probe unexpected sanitized payload: %s", body)
	}

	// Validation rejections: missing driver, missing uri/path, bad timeout.
	for _, payload := range []string{
		`{"uri":"postgres://pg:5432/app"}`,
		`{"driver":"postgresql"}`,
		`{"driver":"postgresql","uri":"postgres://pg:5432/app","timeout":"not-a-duration"}`,
		`{"driver":"postgresql","uri":"postgres://pg:5432/app","kind":"unknown"}`,
	} {
		res := doInfraReq(mux, http.MethodPost, "/api/v1/admin/runtime-config/stores/probe", payload)
		if res.Code != http.StatusUnprocessableEntity || !strings.Contains(res.Body.String(), "runtimeconfig.invalid_topology") {
			t.Fatalf("invalid probe %s = %d body=%s", payload, res.Code, res.Body.String())
		}
	}

	// Admission rate limit blocks probe before reaching Manager.
	prevCalls := mgr.probeCalled
	muxLimited, _ := newInfraTestServer(t, mgr, nil, denyAdmission{retryAfter: 5 * time.Second})
	res := doInfraReq(muxLimited, http.MethodPost, "/api/v1/admin/runtime-config/stores/probe", `{"driver":"postgresql","uri":"postgres://pg:5432/app"}`)
	if res.Code != http.StatusTooManyRequests || !strings.Contains(res.Body.String(), "runtimeconfig.rate_limited") {
		t.Fatalf("rate-limited probe = %d body=%s", res.Code, res.Body.String())
	}
	if mgr.probeCalled != prevCalls {
		t.Fatalf("Manager.ProbeEndpoint should not be called when admission denies")
	}
}

func TestInfrastructureUpsertAndDeleteStoresWithLocksConflictsAndAudit(t *testing.T) {
	mgr := newFakeStorageManager(storageport.ClusterSingleNode)
	mux, aud := newInfraTestServer(t, mgr, nil, nil)

	// 1. Invalid storeId slug returns 422.
	rec := doInfraReq(mux, http.MethodPut, "/api/v1/admin/runtime-config/stores/Bad_ID", `{"endpoint":{"driver":"postgresql","uri":"postgres://pg:5432/app"}}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "runtimeconfig.invalid_topology") {
		t.Fatalf("invalid storeId PUT = %d body=%s", rec.Code, rec.Body.String())
	}

	// 2. Bootstrap config store lock returns 403 runtimeconfig.bootstrap_store_locked + Denied audit.
	rec = doInfraReq(mux, http.MethodPut, "/api/v1/admin/runtime-config/stores/control_local", `{"endpoint":{"driver":"postgresql","uri":"postgres://pg:5432/ctrl"}}`)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "runtimeconfig.bootstrap_store_locked") {
		t.Fatalf("bootstrap lock PUT = %d body=%s", rec.Code, rec.Body.String())
	}
	ev, ok := aud.last()
	if !ok || ev.Action.String() != "admin.infrastructure.store.upsert" || ev.Outcome != audit.Denied {
		t.Fatalf("expected denied upsert audit, got %+v", ev)
	}

	// 3. Upsert new store succeeds, redacts credentials, and records redacted audit target.
	rec = doInfraReq(mux, http.MethodPut, "/api/v1/admin/runtime-config/stores/pg_analytics", `{
		"endpoint": {
			"driver": "postgresql",
			"uri": "postgres://writer:FirstSecretPass@pg-ana.internal:5432/analytics?sslmode=require",
			"database": "analytics",
			"password": "FirstSecretPass"
		},
		"expectedVersion": 1,
		"changeNote": "add analytics replica"
	}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid PUT /stores/pg_analytics = %d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "FirstSecretPass") {
		t.Fatalf("PUT store response leaked password: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"version":2`) || !strings.Contains(rec.Body.String(), `"pg_analytics"`) {
		t.Fatalf("PUT store response missing updated topology: %s", rec.Body.String())
	}
	ev1, _ := aud.last()
	if ev1.Action.String() != "admin.infrastructure.store.upsert" || ev1.Outcome != audit.Succeeded {
		t.Fatalf("unexpected upsert audit event: %+v", ev1)
	}
	if strings.Contains(ev1.Object.String(), "FirstSecretPass") {
		t.Fatalf("audit object leaked secret: %s", ev1.Object.String())
	}
	wantObj := audit.Ref("storage_store", "pg_analytics@postgres://pg-ana.internal:5432/analytics")
	if ev1.Object != wantObj {
		t.Fatalf("audit object = %s, want redacted target ref %s", ev1.Object, wantObj)
	}

	// 4. Stale expectedVersion returns 409 runtimeconfig.version_conflict.
	rec = doInfraReq(mux, http.MethodPut, "/api/v1/admin/runtime-config/stores/pg_analytics", `{
		"endpoint": {"driver": "postgresql", "uri": "postgres://writer:SecondSecretPass@pg-ana.internal:5432/analytics"},
		"expectedVersion": 1
	}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "runtimeconfig.version_conflict") {
		t.Fatalf("stale CAS PUT store = %d body=%s", rec.Code, rec.Body.String())
	}

	// 5. Unknown driver triggers ErrInvalidStorageState -> 422 runtimeconfig.invalid_topology.
	rec = doInfraReq(mux, http.MethodPut, "/api/v1/admin/runtime-config/stores/custom_unknown", `{
		"endpoint": {"driver": "mysterydb", "uri": "mystery://host/db"}
	}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "runtimeconfig.invalid_topology") {
		t.Fatalf("invalid state PUT store = %d body=%s", rec.Code, rec.Body.String())
	}

	// 6. DELETE store still referenced by bindings returns 409 runtimeconfig.store_in_use.
	rec = doInfraReq(mux, http.MethodDelete, "/api/v1/admin/runtime-config/stores/main_mongo", "")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "runtimeconfig.store_in_use") {
		t.Fatalf("DELETE in-use store = %d body=%s", rec.Code, rec.Body.String())
	}
	evDelInUse, _ := aud.last()
	if evDelInUse.Action.String() != "admin.infrastructure.store.delete" || evDelInUse.Outcome != audit.Denied {
		t.Fatalf("expected denied delete audit, got %+v", evDelInUse)
	}

	// 7. DELETE bootstrap store returns 403 runtimeconfig.bootstrap_store_locked.
	rec = doInfraReq(mux, http.MethodDelete, "/api/v1/admin/runtime-config/stores/control_local", "")
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "runtimeconfig.bootstrap_store_locked") {
		t.Fatalf("DELETE bootstrap store = %d body=%s", rec.Code, rec.Body.String())
	}

	// 8. DELETE missing store returns 404 runtimeconfig.store_not_found.
	rec = doInfraReq(mux, http.MethodDelete, "/api/v1/admin/runtime-config/stores/nonexistent_store", "")
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "runtimeconfig.store_not_found") {
		t.Fatalf("DELETE missing store = %d body=%s", rec.Code, rec.Body.String())
	}

	// 9. DELETE with stale expectedVersion returns 409; valid expectedVersion deletes and audits Succeeded.
	rec = doInfraReq(mux, http.MethodDelete, "/api/v1/admin/runtime-config/stores/pg_analytics?expectedVersion=1", "")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "runtimeconfig.version_conflict") {
		t.Fatalf("DELETE stale CAS = %d body=%s", rec.Code, rec.Body.String())
	}
	rec = doInfraReq(mux, http.MethodDelete, "/api/v1/admin/runtime-config/stores/pg_analytics?expectedVersion=2&changeNote=retire", "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"pg_analytics"`) {
		t.Fatalf("valid DELETE store = %d body=%s", rec.Code, rec.Body.String())
	}
	evDelOK, _ := aud.last()
	if evDelOK.Action.String() != "admin.infrastructure.store.delete" || evDelOK.Outcome != audit.Succeeded || evDelOK.Object != audit.Ref("storage_store", "pg_analytics") {
		t.Fatalf("unexpected delete success audit: %+v", evDelOK)
	}
}

func TestInfrastructureStatelessHAForbidsLocalStores(t *testing.T) {
	mgr := newFakeStorageManager(storageport.ClusterStatelessHA)
	mux, _ := newInfraTestServer(t, mgr, nil, nil)

	rec := doInfraReq(mux, http.MethodPut, "/api/v1/admin/runtime-config/stores/local_sqlite", `{
		"endpoint": {
			"driver": "sqlite",
			"path": "./data/local.db"
		}
	}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "runtimeconfig.cluster_local_store_forbidden") {
		t.Fatalf("stateless_ha local store PUT = %d body=%s", rec.Code, rec.Body.String())
	}

	// Inject a local store directly in topology to verify PUT /bindings and POST /migrations also map ErrClusterLocalStore -> 422.
	mgr.topology.Stores["legacy_local"] = storageport.Endpoint{
		ID:       "legacy_local",
		Driver:   "sqlite",
		Kind:     storageport.KindRelational,
		Locality: storageport.LocalityEmbeddedLocal,
		Path:     "./data/legacy.db",
	}
	rec = doInfraReq(mux, http.MethodPut, "/api/v1/admin/runtime-config/bindings", `{
		"bindings": {
			"config": "control_local",
			"default": "legacy_local"
		},
		"forceNonEmpty": true
	}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "runtimeconfig.cluster_local_store_forbidden") {
		t.Fatalf("stateless_ha local binding PUT = %d body=%s", rec.Code, rec.Body.String())
	}

	rec = doInfraReq(mux, http.MethodPost, "/api/v1/admin/runtime-config/migrations", `{
		"scopeKind": "extension",
		"target": "domains.accounts",
		"targetStoreId": "legacy_local"
	}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "runtimeconfig.cluster_local_store_forbidden") {
		t.Fatalf("stateless_ha local migration POST = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestInfrastructureBindingsMigrationRequiredAndForceNonEmpty(t *testing.T) {
	mgr := newFakeStorageManager(storageport.ClusterSingleNode)
	mux, aud := newInfraTestServer(t, mgr, nil, nil)

	// 1. Switching non-empty default store without forceNonEmpty returns 409 runtimeconfig.migration_required.
	rec := doInfraReq(mux, http.MethodPut, "/api/v1/admin/runtime-config/bindings", `{
		"bindings": {
			"config": "control_local",
			"default": "pg_target"
		},
		"expectedVersion": 1,
		"changeNote": "cutover default"
	}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "runtimeconfig.migration_required") {
		t.Fatalf("non-empty binding switch without force = %d body=%s", rec.Code, rec.Body.String())
	}
	evDenied, _ := aud.last()
	if evDenied.Action.String() != "admin.infrastructure.bindings.update" || evDenied.Outcome != audit.Denied {
		t.Fatalf("expected denied bindings audit, got %+v", evDenied)
	}

	// 2. Unknown store returns 422 runtimeconfig.store_not_found.
	rec = doInfraReq(mux, http.MethodPut, "/api/v1/admin/runtime-config/bindings", `{
		"bindings": {
			"config": "control_local",
			"default": "ghost_store"
		}
	}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "runtimeconfig.store_not_found") {
		t.Fatalf("unknown store binding = %d body=%s", rec.Code, rec.Body.String())
	}

	// 3. Attempting to change bootstrap config store returns 403 runtimeconfig.bootstrap_store_locked.
	rec = doInfraReq(mux, http.MethodPut, "/api/v1/admin/runtime-config/bindings", `{
		"bindings": {
			"config": "pg_target",
			"default": "main_mongo"
		}
	}`)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "runtimeconfig.bootstrap_store_locked") {
		t.Fatalf("bootstrap config binding override = %d body=%s", rec.Code, rec.Body.String())
	}

	// 4. forceNonEmpty: true succeeds with 200 and audits Succeeded.
	rec = doInfraReq(mux, http.MethodPut, "/api/v1/admin/runtime-config/bindings", `{
		"bindings": {
			"config": "control_local",
			"default": "pg_target",
			"extensions": {"domains.accounts": "pg_target"}
		},
		"forceNonEmpty": true,
		"expectedVersion": 1,
		"changeNote": "confirmed fresh cutover"
	}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"default":"pg_target"`) || !strings.Contains(rec.Body.String(), `"version":2`) {
		t.Fatalf("forceNonEmpty binding update = %d body=%s", rec.Code, rec.Body.String())
	}
	evOK, _ := aud.last()
	if evOK.Action.String() != "admin.infrastructure.bindings.update" || evOK.Outcome != audit.Succeeded {
		t.Fatalf("expected succeeded bindings audit, got %+v", evOK)
	}

	// 5. Stale expectedVersion returns 409 runtimeconfig.version_conflict.
	rec = doInfraReq(mux, http.MethodPut, "/api/v1/admin/runtime-config/bindings", `{
		"bindings": {"config": "control_local", "default": "pg_target"},
		"expectedVersion": 1
	}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "runtimeconfig.version_conflict") {
		t.Fatalf("stale CAS binding update = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestInfrastructureMigrationsStartConflictListGetAndRouteCoexistence(t *testing.T) {
	mgr := newFakeStorageManager(storageport.ClusterSingleNode)
	mux, aud := newInfraTestServer(t, mgr, nil, nil)

	// 1. Empty GET /migrations returns JSON array [] (never null) and defaults limit to 50.
	rec := doInfraReq(mux, http.MethodGet, "/api/v1/admin/runtime-config/migrations", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"data":[]`) {
		t.Fatalf("empty GET /migrations = %d body=%s", rec.Code, rec.Body.String())
	}
	if mgr.lastListLimit != 50 {
		t.Fatalf("default migration list limit = %d, want 50", mgr.lastListLimit)
	}

	// 2. Invalid migration payloads return 422 runtimeconfig.invalid_migration.
	for _, payload := range []string{
		`{"scopeKind":"invalid","target":"domains.accounts","targetStoreId":"pg_target"}`,
		`{"scopeKind":"extension","target":"","targetStoreId":"pg_target"}`,
		`{"scopeKind":"extension","target":"domains.accounts","targetStoreId":"BAD"}`,
	} {
		res := doInfraReq(mux, http.MethodPost, "/api/v1/admin/runtime-config/migrations", payload)
		if res.Code != http.StatusUnprocessableEntity || !strings.Contains(res.Body.String(), "runtimeconfig.invalid_migration") {
			t.Fatalf("invalid migration %s = %d body=%s", payload, res.Code, res.Body.String())
		}
	}

	// 3. Unknown targetStoreId returns 422 runtimeconfig.store_not_found; invalid role returns 422 runtimeconfig.invalid_topology.
	rec = doInfraReq(mux, http.MethodPost, "/api/v1/admin/runtime-config/migrations", `{"scopeKind":"extension","target":"domains.accounts","targetStoreId":"missing_store"}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "runtimeconfig.store_not_found") {
		t.Fatalf("missing target store migration = %d body=%s", rec.Code, rec.Body.String())
	}
	rec = doInfraReq(mux, http.MethodPost, "/api/v1/admin/runtime-config/migrations", `{"scopeKind":"role","target":"invalid_role","targetStoreId":"pg_target"}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "runtimeconfig.invalid_topology") {
		t.Fatalf("invalid role migration = %d body=%s", rec.Code, rec.Body.String())
	}

	// 4. Active migration conflict returns 409 runtimeconfig.migration_conflict + Denied audit.
	mgr.activeScopes["extension:domains.accounts"] = true
	rec = doInfraReq(mux, http.MethodPost, "/api/v1/admin/runtime-config/migrations", `{"scopeKind":"extension","target":"domains.accounts","targetStoreId":"pg_target"}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "runtimeconfig.migration_conflict") {
		t.Fatalf("conflicting migration = %d body=%s", rec.Code, rec.Body.String())
	}
	evConflict, _ := aud.last()
	if evConflict.Action.String() != "admin.infrastructure.migration.start" || evConflict.Outcome != audit.Denied {
		t.Fatalf("expected denied migration audit, got %+v", evConflict)
	}
	delete(mgr.activeScopes, "extension:domains.accounts")

	// 5. Valid migration start returns 200 with MigrationStatus + Succeeded audit.
	rec = doInfraReq(mux, http.MethodPost, "/api/v1/admin/runtime-config/migrations", `{"scopeKind":"extension","target":"domains.accounts","targetStoreId":"pg_target","copyOnly":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid POST /migrations = %d body=%s", rec.Code, rec.Body.String())
	}
	var startEnv struct {
		Data storageport.MigrationStatus `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &startEnv); err != nil {
		t.Fatalf("decode migration response: %v", err)
	}
	if startEnv.Data.ID != "mig_0001" || !startEnv.Data.CopyOnly || startEnv.Data.State != "completed" {
		t.Fatalf("unexpected migration status: %+v", startEnv.Data)
	}
	evStart, _ := aud.last()
	if evStart.Action.String() != "admin.infrastructure.migration.start" || evStart.Outcome != audit.Succeeded || evStart.Object != audit.Ref("storage_migration", "mig_0001") {
		t.Fatalf("unexpected migration start audit: %+v", evStart)
	}

	// 6. GET /migrations?limit=10 lists the migration; invalid limit returns 422.
	rec = doInfraReq(mux, http.MethodGet, "/api/v1/admin/runtime-config/migrations?limit=10", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"mig_0001"`) || mgr.lastListLimit != 10 {
		t.Fatalf("GET /migrations?limit=10 = %d limit=%d body=%s", rec.Code, mgr.lastListLimit, rec.Body.String())
	}
	rec = doInfraReq(mux, http.MethodGet, "/api/v1/admin/runtime-config/migrations?limit=500", "")
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "runtimeconfig.invalid_migration") {
		t.Fatalf("GET /migrations?limit=500 = %d body=%s", rec.Code, rec.Body.String())
	}

	// 7. GET /migrations/{migrationId} returns 200 when found and 404 when missing.
	rec = doInfraReq(mux, http.MethodGet, "/api/v1/admin/runtime-config/migrations/mig_0001", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"verifiedChecksum":"sha256:abcdef123456"`) {
		t.Fatalf("GET /migrations/mig_0001 = %d body=%s", rec.Code, rec.Body.String())
	}
	rec = doInfraReq(mux, http.MethodGet, "/api/v1/admin/runtime-config/migrations/mig_9999", "")
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "runtimeconfig.migration_not_found") {
		t.Fatalf("GET /migrations/mig_9999 = %d body=%s", rec.Code, rec.Body.String())
	}

	// 8. Coexistence with GET /{namespace}/revisions on the same router.
	rec = doInfraReq(mux, http.MethodGet, "/api/v1/admin/runtime-config/security.headers/revisions", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /security.headers/revisions = %d body=%s", rec.Code, rec.Body.String())
	}
}
