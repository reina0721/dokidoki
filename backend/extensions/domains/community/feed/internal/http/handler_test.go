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
)

type fakeRoutes map[string]http.Handler

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r.Handle; return nil }

type fakeGuard struct{ p access.Principal }

func (g fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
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
	return json.NewDecoder(r.Body).Decode(dst) == nil
}

type fakeNotFound struct{}

func (fakeNotFound) Error() string  { return "not found" }
func (fakeNotFound) NotFound() bool { return true }

type fakeFollowing struct{ ids []string }

func (f fakeFollowing) FollowingAuthors(context.Context, string) ([]string, error) { return f.ids, nil }

type fakeGroups struct{}

func (fakeGroups) GroupAuthors(_ context.Context, _, id string) ([]string, error) {
	if id == "missing" {
		return nil, fakeNotFound{}
	}
	return []string{"author-1"}, nil
}

type fakeVideos struct{}

func (fakeVideos) PageByAuthors(context.Context, []string, int, int) ([]AuthorFeedItem, int64, error) {
	return []AuthorFeedItem{{VideoUUID: "v-1", VideoID: 42, Title: "Hello", AuthorAccountID: "author-1", AuthorUID: 7}}, 1, nil
}
func (fakeVideos) PageByAuthorsFiltered(context.Context, []string, []int64, int, int) ([]AuthorFeedItem, int64, error) {
	return []AuthorFeedItem{{VideoUUID: "v-1", VideoID: 42, Title: "Hello", AuthorAccountID: "author-1", AuthorUID: 7}}, 1, nil
}
func (fakeVideos) CursorByAuthors(context.Context, []string, []int64, int64, int64, bool, int) ([]AuthorFeedItem, bool, error) {
	return []AuthorFeedItem{{VideoUUID: "v-1", VideoID: 42, Title: "Hello", UploadedAt: 1000, AuthorAccountID: "author-1", AuthorUID: 7}}, true, nil
}

type fakeProfiles struct{}

func (fakeProfiles) BatchByAccountIDs(context.Context, []string) (map[string]ProfileCard, error) {
	return map[string]ProfileCard{"author-1": {AccountID: "author-1", UID: 7, Username: "alice", Nickname: "Alice"}}, nil
}
func (fakeProfiles) BatchByUIDs(context.Context, []int64) (map[int64]ProfileCard, error) {
	return nil, nil
}

func TestFeedDBFreeOrchestrationAndI18n(t *testing.T) {
	routes := fakeRoutes{}
	h := Handlers{
		Following: fakeFollowing{ids: []string{"author-1"}},
		Groups:    fakeGroups{},
		Videos:    fakeVideos{},
		Profiles:  fakeProfiles{},
		Guard:     fakeGuard{p: access.Principal{AccountID: "viewer-1", UID: 10}},
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// 1. Default following feed hydrates uploader card cleanly
	rec := httptest.NewRecorder()
	routes["GET /api/v1/feed"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/feed?page=1&pageSize=10", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"uploaderUsername":"alice"`) || !strings.Contains(rec.Body.String(), `"videoId":42`) {
		t.Fatalf("unexpected feed response: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Missing groupId returns 404 localized zh-Hans
	req := httptest.NewRequest(http.MethodGet, "/api/v1/feed?groupId=missing", nil)
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["GET /api/v1/feed"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || rec.Header().Get("Content-Language") != "zh-Hans" || !strings.Contains(rec.Body.String(), `"feed.group_not_found"`) {
		t.Fatalf("unexpected missing group response: %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}
}
