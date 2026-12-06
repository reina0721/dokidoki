package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/interactive/api"
)

type fakeRoutes map[string]http.Handler

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r.Handle; return nil }

type fakeGuard struct{ p *access.Principal }

func (g fakeGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}
func (g fakeGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, *g.p) }
}
func (g fakeGuard) CheckCompliance(_ http.ResponseWriter, _ *http.Request, _ *access.Principal, _ string, _ bool) (access.ComplianceDecision, bool) {
	return access.ComplianceDecision{Allowed: true}, true
}

type stubResponder struct{}

func (stubResponder) OK(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}
func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}
func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }
func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message}})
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

type fakeVideoAccess struct {
	info VideoAccessInfo
}

func (f fakeVideoAccess) ResolveAccess(context.Context, string) (VideoAccessInfo, bool, error) {
	return f.info, true, nil
}
func (f fakeVideoAccess) VerifyUnlockToken(_ context.Context, _, tok string) (bool, error) {
	return tok == "unlock-ok", nil
}

type memInteractiveStore struct {
	graph *api.Graph
}

func (m *memInteractiveStore) GetGraph(context.Context, string) (api.Graph, error) {
	if m.graph == nil {
		return api.Graph{}, api.ErrNotFound
	}
	return *m.graph, nil
}
func (m *memInteractiveStore) UpsertGraph(_ context.Context, g api.Graph) (api.Graph, error) {
	cp := g
	m.graph = &cp
	return g, nil
}
func (m *memInteractiveStore) DeleteGraph(context.Context, string) error {
	if m.graph == nil {
		return api.ErrNotFound
	}
	m.graph = nil
	return nil
}
func (m *memInteractiveStore) RecordEndingReach(_ context.Context, vid, _, code string, now int64) (api.ReachResult, error) {
	return api.ReachResult{VideoUUID: vid, EndingCode: code, NewlyReached: true, ReachCount: 1, ReachedAt: now}, nil
}
func (m *memInteractiveStore) GetStats(_ context.Context, vid, _ string) (api.GraphStats, error) {
	return api.GraphStats{
		VideoUUID:            vid,
		TotalReaches:         1,
		Endings:              []api.EndingStat{{EndingCode: "e1", ReachCount: 1, Percentage: 100}},
		ViewerReachedEndings: []string{"e1"},
	}, nil
}

func TestInteractiveHTTPRoutesAndAccessControl(t *testing.T) {
	st := &memInteractiveStore{}
	va := fakeVideoAccess{info: VideoAccessInfo{
		VideoUUID:       "vid-uuid-1",
		AuthorAccountID: "owner-1",
		CoCreatorIDs:    []string{"cocreator-1"},
		Status:          "published",
		Visibility:      "password",
		PartIDs:         []string{"1", "2"},
	}}

	ownerP := &access.Principal{AccountID: "owner-1", UID: 1}
	viewerP := &access.Principal{AccountID: "viewer-2", UID: 2}

	ownerRoutes := fakeRoutes{}
	if err := (Handlers{Store: st, Videos: va, Guard: fakeGuard{p: ownerP}, Responder: stubResponder{}}).Register(ownerRoutes); err != nil {
		t.Fatal(err)
	}
	if len(ownerRoutes) != 5 {
		t.Fatalf("expected 5 routes, got %d", len(ownerRoutes))
	}

	// 1. Owner PUTs valid graph -> 200 OK.
	body := `{"entryNodeId":"n1","nodes":[{"nodeId":"n1","partId":"1","isEnding":false,"choices":[{"choiceId":"c1","label":"End","triggerAtSeconds":5,"durationSeconds":3,"targetNodeId":"n2"}]},{"nodeId":"n2","partId":"2","isEnding":true,"endingCode":"e1","endingTitle":"End 1","choices":[]}]}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/videos/vid-uuid-1/interactive-graph", strings.NewReader(body))
	req.SetPathValue("videoRef", "vid-uuid-1")
	rec := httptest.NewRecorder()
	ownerRoutes["PUT /api/v1/videos/{videoRef}/interactive-graph"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"entryNodeId":"n1"`) {
		t.Fatalf("PUT graph failed: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Non-owner PUT -> 403 interactive.forbidden.
	viewerRoutes := fakeRoutes{}
	if err := (Handlers{Store: st, Videos: va, Guard: fakeGuard{p: viewerP}, Responder: stubResponder{}}).Register(viewerRoutes); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodPut, "/api/v1/videos/vid-uuid-1/interactive-graph", strings.NewReader(body))
	req.SetPathValue("videoRef", "vid-uuid-1")
	rec = httptest.NewRecorder()
	viewerRoutes["PUT /api/v1/videos/{videoRef}/interactive-graph"].ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "interactive.forbidden") {
		t.Fatalf("non-owner PUT must fail 403, got %d %s", rec.Code, rec.Body.String())
	}

	// 3. Viewer GET without unlock token -> 403 interactive.password_required; with token -> 200 OK.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/videos/vid-uuid-1/interactive-graph", nil)
	req.SetPathValue("videoRef", "vid-uuid-1")
	rec = httptest.NewRecorder()
	viewerRoutes["GET /api/v1/videos/{videoRef}/interactive-graph"].ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "interactive.password_required") {
		t.Fatalf("expected 403 password_required, got %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/videos/vid-uuid-1/interactive-graph", nil)
	req.SetPathValue("videoRef", "vid-uuid-1")
	req.Header.Set("X-Video-Access-Token", "unlock-ok")
	rec = httptest.NewRecorder()
	viewerRoutes["GET /api/v1/videos/{videoRef}/interactive-graph"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("unlocked GET failed: %d %s", rec.Code, rec.Body.String())
	}

	// 4. Viewer POST reach & GET stats with unlock token -> 200 OK.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/videos/vid-uuid-1/interactive-graph/endings/e1/reach", nil)
	req.SetPathValue("videoRef", "vid-uuid-1")
	req.SetPathValue("endingCode", "e1")
	req.Header.Set("X-Video-Access-Token", "unlock-ok")
	rec = httptest.NewRecorder()
	viewerRoutes["POST /api/v1/videos/{videoRef}/interactive-graph/endings/{endingCode}/reach"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"newlyReached":true`) {
		t.Fatalf("reach failed: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/videos/vid-uuid-1/interactive-graph/stats", nil)
	req.SetPathValue("videoRef", "vid-uuid-1")
	req.Header.Set("X-Video-Access-Token", "unlock-ok")
	rec = httptest.NewRecorder()
	viewerRoutes["GET /api/v1/videos/{videoRef}/interactive-graph/stats"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"totalReaches":1`) {
		t.Fatalf("stats failed: %d %s", rec.Code, rec.Body.String())
	}

	// 5. Owner DELETE -> 204.
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/videos/vid-uuid-1/interactive-graph", nil)
	req.SetPathValue("videoRef", "vid-uuid-1")
	rec = httptest.NewRecorder()
	ownerRoutes["DELETE /api/v1/videos/{videoRef}/interactive-graph"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE failed: %d %s", rec.Code, rec.Body.String())
	}
}
