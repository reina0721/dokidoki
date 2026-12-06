package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/badges/api"
)

type fakeRoutes map[string]transport.Route

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r; return nil }

type fakeGuard struct{ p access.Principal }

func (g fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}
func (g fakeGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}
func (g fakeGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}

type stubResponder struct{}

func (stubResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m}) // Test recorder write never needs retry handling.
}
func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data}) // Test recorder write never needs retry handling.
}
func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Language", spec.Locale)
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message}}) // Test recorder write never needs retry handling.
}
func (stubResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type fakeAudit struct {
	events []audit.Event
}

func (a *fakeAudit) Record(_ context.Context, e audit.Event) error {
	a.events = append(a.events, e)
	return nil
}

type fakeAccounts struct {
	byUID map[int64]AccountSummary
}

func (a fakeAccounts) ByAccountID(context.Context, string) (AccountSummary, bool, error) {
	return AccountSummary{}, false, nil
}
func (a fakeAccounts) ByUID(_ context.Context, uid int64) (AccountSummary, bool, error) {
	v, ok := a.byUID[uid]
	return v, ok, nil
}
func (a fakeAccounts) BatchByAccountIDs(context.Context, []string) (map[string]AccountSummary, error) {
	return nil, nil
}
func (a fakeAccounts) BatchByUIDs(context.Context, []int64) (map[int64]AccountSummary, error) {
	return nil, nil
}

type memBadgeStore struct {
	apps   map[string]api.Application
	verifs map[string]api.Verification
}

func newMemBadgeStore() *memBadgeStore {
	return &memBadgeStore{
		apps:   map[string]api.Application{},
		verifs: map[string]api.Verification{},
	}
}

func (m *memBadgeStore) BatchByAccountIDs(context.Context, []string) (map[string]api.OfficialBadge, error) {
	return map[string]api.OfficialBadge{}, nil
}
func (m *memBadgeStore) SubmitApplication(_ context.Context, in api.SubmitApplicationInput) (api.Application, error) {
	for _, a := range m.apps {
		if a.AccountID == in.AccountID && a.Status == api.StatusPending {
			return api.Application{}, api.ErrPendingApplicationExists
		}
	}
	app := api.Application{
		ApplicationID:     "app-1",
		AccountID:         in.AccountID,
		UID:               in.UID,
		Tier:              in.Tier,
		Title:             in.Title,
		Category:          in.Category,
		EvidenceNote:      in.EvidenceNote,
		EvidenceAssetKeys: in.EvidenceAssetKeys,
		Status:            api.StatusPending,
		CreatedAt:         1700000000000,
	}
	m.apps[app.ApplicationID] = app
	return app, nil
}
func (m *memBadgeStore) GetMe(_ context.Context, accountID string) (*api.Verification, []api.Application, error) {
	var active *api.Verification
	if v, ok := m.verifs[accountID]; ok {
		cp := v
		active = &cp
	}
	var apps []api.Application
	for _, a := range m.apps {
		if a.AccountID == accountID {
			apps = append(apps, a)
		}
	}
	return active, apps, nil
}
func (m *memBadgeStore) ListApplications(_ context.Context, q api.ListApplicationsQuery) ([]api.Application, int64, error) {
	var out []api.Application
	for _, a := range m.apps {
		if q.Status == "" || a.Status == q.Status {
			out = append(out, a)
		}
	}
	return out, int64(len(out)), nil
}
func (m *memBadgeStore) ApproveApplication(_ context.Context, id string, in api.ReviewDecisionInput) (api.Application, api.Verification, error) {
	a, ok := m.apps[id]
	if !ok {
		return api.Application{}, api.Verification{}, api.ErrNotFound
	}
	if a.Status != api.StatusPending {
		return api.Application{}, api.Verification{}, api.ErrApplicationNotPending
	}
	a.Status = api.StatusApproved
	a.ReviewNote = in.ReviewNote
	a.ReviewerAccountID = in.ReviewerAccountID
	a.ReviewedAt = 1700000005000
	m.apps[id] = a
	v := api.Verification{
		AccountID: a.AccountID,
		UID:       a.UID,
		Tier:      a.Tier,
		Title:     a.Title,
		Category:  a.Category,
		GrantedBy: in.ReviewerAccountID,
		GrantedAt: 1700000005000,
		ExpiresAt: in.ExpiresAt,
	}
	m.verifs[a.AccountID] = v
	return a, v, nil
}
func (m *memBadgeStore) RejectApplication(_ context.Context, id string, in api.ReviewDecisionInput) (api.Application, error) {
	a, ok := m.apps[id]
	if !ok {
		return api.Application{}, api.ErrNotFound
	}
	if a.Status != api.StatusPending {
		return api.Application{}, api.ErrApplicationNotPending
	}
	a.Status = api.StatusRejected
	a.ReviewNote = in.ReviewNote
	a.ReviewerAccountID = in.ReviewerAccountID
	a.ReviewedAt = 1700000005000
	m.apps[id] = a
	return a, nil
}
func (m *memBadgeStore) Grant(_ context.Context, in api.GrantInput) (api.Verification, error) {
	v := api.Verification{
		AccountID: in.AccountID,
		UID:       in.UID,
		Tier:      in.Tier,
		Title:     in.Title,
		Category:  in.Category,
		GrantedBy: in.GrantedBy,
		GrantedAt: 1700000010000,
		ExpiresAt: in.ExpiresAt,
	}
	m.verifs[in.AccountID] = v
	return v, nil
}
func (m *memBadgeStore) Revoke(_ context.Context, accountID string) (bool, error) {
	if _, ok := m.verifs[accountID]; !ok {
		return false, nil
	}
	delete(m.verifs, accountID)
	return true, nil
}
func (m *memBadgeStore) AnonymizeAccount(context.Context, string) error        { return nil }
func (m *memBadgeStore) ExportAccountData(context.Context, string) ([]byte, error) { return []byte("{}"), nil }

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func TestBadgesHTTPWorkflowAuditAndI18n(t *testing.T) {
	routes := fakeRoutes{}
	store := newMemBadgeStore()
	aud := &fakeAudit{}
	h := Handlers{
		Store: store,
		Accounts: fakeAccounts{byUID: map[int64]AccountSummary{
			1001: {AccountID: "acct-1", UID: 1001},
		}},
		Guard:     fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 1001}},
		Responder: stubResponder{},
		Audit:     aud,
		Clock:     fixedClock{t: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 7 {
		t.Fatalf("expected 7 routes, got %d", len(routes))
	}
	if routes["GET /api/v1/admin/official-verifications/applications"].Permission != "admin.verifications.read" {
		t.Fatal("missing admin.verifications.read permission on list route")
	}

	// Submit valid application.
	body := `{"tier":"creator_yellow","title":"Top Creator","category":"video","evidenceNote":"My verified links","evidenceAssetKeys":["k1"]}`
	rec := httptest.NewRecorder()
	routes["POST /api/v1/me/official-verification"].Handle.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/me/official-verification", bytes.NewBufferString(body)))
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"status":"pending"`) {
		t.Fatalf("unexpected submit response: %d %s", rec.Code, rec.Body.String())
	}

	// Duplicate submit returns localized zh-Hans 409.
	req := httptest.NewRequest(http.MethodPost, "/api/v1/me/official-verification", bytes.NewBufferString(body))
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["POST /api/v1/me/official-verification"].Handle.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || rec.Header().Get("Content-Language") != "zh-Hans" || !strings.Contains(rec.Body.String(), `"badges.pending_application_exists"`) {
		t.Fatalf("unexpected duplicate response: %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}

	// Admin approve with future expiresAt emits audit badges.application.approve.
	approveReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/official-verifications/applications/app-1/approve", bytes.NewBufferString(`{"reviewNote":"ok","expiresAt":"2027-01-01T00:00:00Z"}`))
	approveReq.SetPathValue("applicationId", "app-1")
	rec = httptest.NewRecorder()
	routes["POST /api/v1/admin/official-verifications/applications/{applicationId}/approve"].Handle.ServeHTTP(rec, approveReq)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"approved"`) {
		t.Fatalf("unexpected approve response: %d %s", rec.Code, rec.Body.String())
	}

	// GET /api/v1/me/official-verification returns active badge.
	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/official-verification"].Handle.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me/official-verification", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"title":"Top Creator"`) {
		t.Fatalf("unexpected get me response: %d %s", rec.Code, rec.Body.String())
	}

	// Admin direct grant + revoke emit audits.
	grantReq := httptest.NewRequest(http.MethodPut, "/api/v1/admin/users/1001/official-verification", bytes.NewBufferString(`{"tier":"domain_expert","title":"Go Architect","category":"tech"}`))
	grantReq.SetPathValue("uid", "1001")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/admin/users/{uid}/official-verification"].Handle.ServeHTTP(rec, grantReq)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"tier":"domain_expert"`) {
		t.Fatalf("unexpected grant response: %d %s", rec.Code, rec.Body.String())
	}

	revokeReq := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/users/1001/official-verification", nil)
	revokeReq.SetPathValue("uid", "1001")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/admin/users/{uid}/official-verification"].Handle.ServeHTTP(rec, revokeReq)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("unexpected revoke response: %d %s", rec.Code, rec.Body.String())
	}

	if len(aud.events) != 3 ||
		aud.events[0].Action.String() != "badges.application.approve" ||
		aud.events[1].Action.String() != "badges.grant" ||
		aud.events[2].Action.String() != "badges.revoke" {
		t.Fatalf("unexpected audit events: %+v", aud.events)
	}
}
