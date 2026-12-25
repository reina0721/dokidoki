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
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
)

type fakeRoutes map[string]http.Handler

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r.Handle; return nil }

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
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}
func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}
func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Language", spec.Locale)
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

type fakeRepo struct{}

func (fakeRepo) Create(_ context.Context, in api.CreateInput) (api.Group, error) {
	return api.Group{GroupID: "01950000-0000-7000-8000-000000000010", OwnerID: in.OwnerAccountID, Name: in.Name, MemberIDs: []string{}}, nil
}
func (fakeRepo) List(context.Context, api.ListQuery) ([]api.Group, int64, error) {
	return []api.Group{{GroupID: "g1", Name: "Music"}}, 1, nil
}
func (fakeRepo) Update(_ context.Context, in api.UpdateInput) (api.Group, error) {
	if in.GroupID == "missing" {
		return api.Group{}, api.ErrNotFound
	}
	return api.Group{GroupID: in.GroupID, Name: "Updated"}, nil
}
func (fakeRepo) DeleteOwned(_ context.Context, _, id string) error {
	if id == "missing" {
		return api.ErrNotFound
	}
	return nil
}
func (fakeRepo) AddMembers(_ context.Context, _, id string, _ []int64, _ int64) (api.Group, error) {
	return api.Group{GroupID: id, MemberIDs: []string{"acct-2"}}, nil
}
func (fakeRepo) RemoveMember(context.Context, string, string, int64, int64) error { return nil }
func (fakeRepo) AdminApprove(_ context.Context, id string, _ int64) error {
	if id == "missing" {
		return api.ErrNotFound
	}
	return nil
}
func (fakeRepo) AdminReject(_ context.Context, in api.AdminRejectInput) (api.Group, error) {
	if in.GroupID == "missing" {
		return api.Group{}, api.ErrNotFound
	}
	name := "Pending"
	if in.ResetName {
		name = "Follow Group"
	}
	return api.Group{GroupID: in.GroupID, OwnerID: "acct-1", Name: name, PendingReview: false}, nil
}
func (fakeRepo) AdminDelete(_ context.Context, id string) error {
	if id == "missing" {
		return api.ErrNotFound
	}
	return nil
}
func (fakeRepo) ListPending(context.Context, int, int) ([]api.Group, int64, error) {
	return []api.Group{{GroupID: "g1", Name: "Pending", PendingReview: true}}, 1, nil
}

type fakeCovers struct{}

func (fakeCovers) GroupCover(context.Context, string) (string, string, error) {
	return "https://uploads.example/cover", "feed-group-cover-acct-1-abc", nil
}

func TestFeedGroupsModernRESTAndAdminFixes(t *testing.T) {
	routes := fakeRoutes{}
	h := Handlers{
		Store:     fakeRepo{},
		Covers:    fakeCovers{},
		Guard:     fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 11 {
		t.Fatalf("expected 11 feedgroups routes, got %d", len(routes))
	}

	// 1. Cover upload session -> 201 Created UploadGrant (fixes 204 bug!)
	rec := httptest.NewRecorder()
	routes["POST /api/v1/feed-groups/cover-upload-sessions"].ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/feed-groups/cover-upload-sessions", nil))
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"uploadUrl":"https://uploads.example/cover"`) {
		t.Fatalf("unexpected cover upload grant: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Admin approve -> 200 OK {approved: true} (fixes legacy success:false!)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/feed-groups/g1/approve", nil)
	req.SetPathValue("groupId", "g1")
	rec = httptest.NewRecorder()
	routes["POST /api/v1/admin/feed-groups/{groupId}/approve"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"approved":true`) {
		t.Fatalf("unexpected admin approve: %d %s", rec.Code, rec.Body.String())
	}

	// 2b. Admin reject -> 200 OK non-destructive sanitize
	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/feed-groups/g1/reject", strings.NewReader(`{"clearCover":true,"resetName":true}`))
	req.SetPathValue("groupId", "g1")
	rec = httptest.NewRecorder()
	routes["POST /api/v1/admin/feed-groups/{groupId}/reject"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"Follow Group"`) {
		t.Fatalf("unexpected admin reject: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Admin delete -> 204 No Content (fixes legacy success:false & DELETE body!)
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/admin/feed-groups/g1", nil)
	req.SetPathValue("groupId", "g1")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/admin/feed-groups/{groupId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 on admin delete, got %d", rec.Code)
	}

	// 4. Missing group -> 404 localized zh-Hans (no silent upsert!)
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/me/feed-groups/missing", strings.NewReader(`{"name":"Test"}`))
	req.SetPathValue("groupId", "missing")
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["PATCH /api/v1/me/feed-groups/{groupId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || rec.Header().Get("Content-Language") != "zh-Hans" || !strings.Contains(rec.Body.String(), `"feedgroups.not_found"`) {
		t.Fatalf("unexpected 404: %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}
}
