package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
)

type fakeRoutes map[string]http.Handler

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r.Handle; return nil }

type muxRoutes struct{ mux *http.ServeMux }

func (m muxRoutes) AddRoute(r transport.Route) error {
	m.mux.Handle(r.Method+" "+r.Path, r.Handle)
	return nil
}

type fakeGuard struct{ p access.Principal }

func (g fakeGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, &g.p) }
}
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
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message, Params: spec.Params}})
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

type fakeCommentStore struct {
	nextFloor     int64
	lastCreate    api.CreateInput
	lastList      api.ListQuery
	lastIsAdmin   bool
	createErr     error
	pinErr        error
	approveErr    error
	rejectErr     error
	listRepliesFn func(api.ReplyListQuery) ([]api.Comment, *api.ReplyCursor, bool, error)
}

func (f *fakeCommentStore) Create(_ context.Context, in api.CreateInput) (api.Comment, error) {
	f.lastCreate = in
	if f.createErr != nil {
		return api.Comment{}, f.createErr
	}
	var floor int64
	if in.ParentCommentID == "" {
		f.nextFloor++
		floor = f.nextFloor
	}
	return api.Comment{
		CommentID:     "01950000-0000-7000-8000-000000000201",
		TargetType:    in.TargetType,
		TargetID:      in.TargetRef,
		VideoUUID:     "v-1",
		VideoID:       42,
		Floor:         floor,
		AuthorUID:     in.AuthorUID,
		Text:          in.Text,
		Images:        in.Images,
		StickerID:     in.StickerID,
		BlockID:       in.BlockID,
		ParagraphHash: in.ParagraphHash,
		QuoteExcerpt:  in.QuoteExcerpt,
		Sage:          in.Sage,
		IPRegion:      in.IPRegion,
	}, nil
}
func (f *fakeCommentStore) List(_ context.Context, q api.ListQuery) ([]api.Comment, int64, error) {
	f.lastList = q
	return []api.Comment{{CommentID: "c-1", TargetType: q.TargetType, TargetID: q.TargetRef, Floor: 1, Text: "First!"}}, 1, nil
}
func (f *fakeCommentStore) Delete(context.Context, string, string, bool, int64) error { return nil }
func (f *fakeCommentStore) Vote(_ context.Context, id, _, dir string, _ int64) (api.VoteSummary, error) {
	return api.VoteSummary{CommentID: id, Upvotes: 1, ViewerVote: dir, AuthorLiked: dir == api.VoteUp}, nil
}
func (f *fakeCommentStore) RemoveVote(context.Context, string, string) error { return nil }
func (f *fakeCommentStore) ListReplies(_ context.Context, q api.ReplyListQuery) ([]api.Comment, *api.ReplyCursor, bool, error) {
	if f.listRepliesFn != nil {
		return f.listRepliesFn(q)
	}
	return []api.Comment{{CommentID: "r-1", RootCommentID: q.RootCommentID, Text: "Reply 1"}}, &api.ReplyCursor{CreatedAt: 1000, CommentID: "r-1"}, true, nil
}
func (f *fakeCommentStore) GetThread(_ context.Context, commentID, _, _ string) (api.ThreadResult, error) {
	return api.ThreadResult{
		FocusCommentID: commentID,
		RootCommentID:  "root-1",
		Comments:       []api.Comment{{CommentID: "root-1", Floor: 1, Text: "Root"}, {CommentID: commentID, RootCommentID: "root-1", Text: "Reply"}},
	}, nil
}
func (f *fakeCommentStore) Pin(_ context.Context, commentID, _ string, isAdmin bool, _ int64) (api.Comment, error) {
	f.lastIsAdmin = isAdmin
	if f.pinErr != nil {
		return api.Comment{}, f.pinErr
	}
	return api.Comment{CommentID: commentID, Pinned: true}, nil
}
func (f *fakeCommentStore) Unpin(_ context.Context, _, _ string, isAdmin bool, _ int64) error {
	f.lastIsAdmin = isAdmin
	return nil
}
func (f *fakeCommentStore) Feature(_ context.Context, commentID, _ string, isAdmin bool, _ int64) (api.Comment, error) {
	f.lastIsAdmin = isAdmin
	return api.Comment{CommentID: commentID, Featured: true}, nil
}
func (f *fakeCommentStore) Unfeature(_ context.Context, _, _ string, isAdmin bool, _ int64) error {
	f.lastIsAdmin = isAdmin
	return nil
}
func (f *fakeCommentStore) ListPending(_ context.Context, q api.PendingListQuery) ([]api.Comment, int64, error) {
	f.lastIsAdmin = q.IsAdmin
	return []api.Comment{{CommentID: "pend-1", ModerationStatus: api.ModerationPending, Text: "Pending"}}, 1, nil
}
func (f *fakeCommentStore) Approve(_ context.Context, commentID, _ string, isAdmin bool, _ int64) (api.Comment, error) {
	f.lastIsAdmin = isAdmin
	if f.approveErr != nil {
		return api.Comment{}, f.approveErr
	}
	return api.Comment{CommentID: commentID, ModerationStatus: api.ModerationApproved}, nil
}
func (f *fakeCommentStore) Reject(_ context.Context, _, _ string, isAdmin bool, _ int64) error {
	f.lastIsAdmin = isAdmin
	return f.rejectErr
}
func (f *fakeCommentStore) ParagraphCounts(_ context.Context, targetType, targetRef, _, _ string) (api.ParagraphCountsResult, error) {
	return api.ParagraphCountsResult{TargetType: targetType, TargetID: targetRef, Counts: map[string]int64{"p1": 3, "p2": 1}}, nil
}
func (f *fakeCommentStore) BlockCounts(_ context.Context, targetType, targetRef, _, _ string) (api.ParagraphCountsResult, error) {
	return api.ParagraphCountsResult{TargetType: targetType, TargetID: targetRef, Counts: map[string]int64{"blk_1": 4, "p2": 1}}, nil
}

type fakeSigner struct {
	lastPurpose     string
	lastContentType string
	lastMaxBytes    int64
}

func (s *fakeSigner) SignDirectUpload(_ context.Context, owner, purpose, contentType string, maxBytes int64) (DirectUploadGrant, error) {
	s.lastPurpose = purpose
	s.lastContentType = contentType
	s.lastMaxBytes = maxBytes
	return DirectUploadGrant{
		AssetKey:  "comment-img-" + owner,
		UploadURL: "https://upload.example/comment-img",
		Method:    http.MethodPut,
		ExpiresAt: time.Now().Add(10 * time.Minute).UnixMilli(),
	}, nil
}

type fakePeer struct{ ip netip.Addr }

func (f fakePeer) ClientIP(*http.Request) (netip.Addr, bool) { return f.ip, f.ip.IsValid() }
func (fakePeer) SanitizeIP(a netip.Addr) string              { return geoip.SanitizeAddr(a) }

type fakeGeoIP struct{ loc geoip.Location }

func (f fakeGeoIP) LookupIP(context.Context, netip.Addr, []string) (geoip.Location, bool, error) {
	return f.loc, true, nil
}

type fakePerms struct{ allow bool }

func (f fakePerms) AllowedPermission(context.Context, access.Principal, string) (bool, error) {
	return f.allow, nil
}

type fakeAudit struct{ events []audit.Event }

func (a *fakeAudit) Record(_ context.Context, e audit.Event) error {
	a.events = append(a.events, e)
	return nil
}

type denyOriginAdmission struct{}

func (denyOriginAdmission) AllowOrigin(context.Context, admission.Class) bool { return false }
func (denyOriginAdmission) Begin(context.Context, admission.Class, admission.Subject) (func(), bool) {
	return func() {}, true
}

func TestCommentsImmutableFloorAndModernREST(t *testing.T) {
	st := &fakeCommentStore{}
	routes := fakeRoutes{}
	h := Handlers{Store: st, Guard: fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}}, Responder: stubResponder{}}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 22 {
		t.Fatalf("expected 22 comments routes, got %d", len(routes))
	}

	// 1. Emit comment allocates monotonic floor 1 -> 201 Created
	req := httptest.NewRequest(http.MethodPost, "/api/v1/videos/42/comments", strings.NewReader(`{"text":"Awesome video!"}`))
	req.SetPathValue("videoRef", "42")
	rec := httptest.NewRecorder()
	routes["POST /api/v1/videos/{videoRef}/comments"].ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"floor":1`) {
		t.Fatalf("unexpected comment create: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Delete comment -> 204 No Content, next comment gets immutable floor 2!
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/comments/01950000-0000-7000-8000-000000000201", nil)
	req.SetPathValue("commentId", "01950000-0000-7000-8000-000000000201")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/comments/{commentId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/videos/42/comments", strings.NewReader(`{"text":"Second!"}`))
	req.SetPathValue("videoRef", "42")
	rec = httptest.NewRecorder()
	routes["POST /api/v1/videos/{videoRef}/comments"].ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"floor":2`) {
		t.Fatalf("expected immutable floor 2, got %d %s", rec.Code, rec.Body.String())
	}

	// 3. Empty comment rejected localized zh-Hans
	req = httptest.NewRequest(http.MethodPost, "/api/v1/videos/42/comments", strings.NewReader(`{"text":"   "}`))
	req.SetPathValue("videoRef", "42")
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["POST /api/v1/videos/{videoRef}/comments"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Language") != "zh-Hans" {
		t.Fatalf("expected 422 zh-Hans, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestAllRoutesRegisterInServeMuxWithoutConflictAndWave5HTTP(t *testing.T) {
	st := &fakeCommentStore{}
	signer := &fakeSigner{}
	aud := &fakeAudit{}
	mux := http.NewServeMux()
	h := Handlers{
		Store:         st,
		Guard:         fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder:     stubResponder{},
		Audit:         aud,
		PurposeUpload: signer,
		PeerExtractor: fakePeer{ip: netip.MustParseAddr("203.0.113.5")},
		GeoIP:         fakeGeoIP{loc: geoip.Location{CountryCode: "JP", RegionName: "Tokyo"}},
		Permissions:   fakePerms{allow: true},
	}
	if err := h.Register(muxRoutes{mux: mux}); err != nil {
		t.Fatalf("ServeMux register failed: %v", err)
	}

	// Polymorphic POST with sticker-only (empty text allowed!) + IP region stamping
	req := httptest.NewRequest(http.MethodPost, "/api/v1/comments/article/art-42", strings.NewReader(`{"text":"","stickerId":"stk-happy","paragraphHash":"p-hash-1"}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("sticker-only polymorphic POST failed: %d %s", rec.Code, rec.Body.String())
	}
	if st.lastCreate.TargetType != "article" || st.lastCreate.TargetRef != "art-42" || st.lastCreate.ParagraphHash != "p-hash-1" {
		t.Fatalf("unexpected create input: %+v", st.lastCreate)
	}
	if st.lastCreate.IPRegion == nil || st.lastCreate.IPRegion.CountryCode != "JP" || st.lastCreate.IPRegion.RegionName != "Tokyo" {
		t.Fatalf("expected IP region JP/Tokyo, got %+v", st.lastCreate.IPRegion)
	}

	// Too many images (>4) rejected with comments.too_many_images
	req = httptest.NewRequest(http.MethodPost, "/api/v1/comments/moment/m-1", strings.NewReader(`{"text":"hi","images":["a","b","c","d","e"]}`))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"comments.too_many_images"`) {
		t.Fatalf("expected 422 too_many_images, got %d %s", rec.Code, rec.Body.String())
	}

	// Image upload session route dispatches cleanly without conflicting with {targetType}/{targetRef}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/comments/image-upload-sessions", strings.NewReader(`{"contentType":"image/webp"}`))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || signer.lastPurpose != "comment-image" || signer.lastContentType != "image/webp" || signer.lastMaxBytes != commentImageMaxBytes {
		t.Fatalf("unexpected upload session response: %d %s signer=%+v", rec.Code, rec.Body.String(), signer)
	}

	// Origin-denied upload signing -> 403 comments.origin_denied
	muxDenied := http.NewServeMux()
	hDenied := h
	hDenied.Admission = denyOriginAdmission{}
	if err := hDenied.Register(muxRoutes{mux: muxDenied}); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/comments/image-upload-sessions", strings.NewReader(`{}`))
	rec = httptest.NewRecorder()
	muxDenied.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"comments.origin_denied"`) {
		t.Fatalf("expected 403 origin_denied, got %d %s", rec.Code, rec.Body.String())
	}

	// Replies, Thread, Pending, Paragraph-Counts all route cleanly in ServeMux
	for _, tc := range []struct {
		method, path string
		wantCode     int
		wantSubstr   string
	}{
		{http.MethodGet, "/api/v1/comments/article/art-42?sortBy=hot&authorOnly=true&paragraphHash=p1&previewReplies=2", http.StatusOK, `"c-1"`},
		{http.MethodGet, "/api/v1/comments/c-root/replies?limit=10", http.StatusOK, `"nextCursor":"eyJ0IjoxMDAwLCJpZCI6InItMSJ9"`},
		{http.MethodGet, "/api/v1/comments/c-reply/thread", http.StatusOK, `"focusCommentId":"c-reply"`},
		{http.MethodGet, "/api/v1/comments/article/art-42/pending", http.StatusOK, `"pend-1"`},
		{http.MethodGet, "/api/v1/comments/article/art-42/paragraph-counts", http.StatusOK, `"p1":3`},
		{http.MethodGet, "/api/v1/comments/article/art-42/block-counts", http.StatusOK, `"blk_1":4`},
		{http.MethodPut, "/api/v1/comments/c-1/pin", http.StatusOK, `"pinned":true`},
		{http.MethodDelete, "/api/v1/comments/c-1/pin", http.StatusNoContent, ""},
		{http.MethodPut, "/api/v1/comments/c-1/feature", http.StatusOK, `"featured":true`},
		{http.MethodDelete, "/api/v1/comments/c-1/feature", http.StatusNoContent, ""},
		{http.MethodPost, "/api/v1/comments/c-1/approve", http.StatusOK, `"approved"`},
		{http.MethodPost, "/api/v1/comments/c-1/reject", http.StatusNoContent, ""},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != tc.wantCode || (tc.wantSubstr != "" && !strings.Contains(rec.Body.String(), tc.wantSubstr)) {
			t.Fatalf("%s %s: status=%d body=%s (want %d containing %q)", tc.method, tc.path, rec.Code, rec.Body.String(), tc.wantCode, tc.wantSubstr)
		}
	}
	if !st.lastIsAdmin || len(aud.events) < 6 {
		t.Fatalf("expected admin permission propagated and audit events recorded, isAdmin=%v events=%d", st.lastIsAdmin, len(aud.events))
	}

	// Follow-duration-required error renders {days} parameter in zh-Hans
	st.createErr = &api.FollowDurationError{RequiredDays: 7}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/comments/video/v-1", strings.NewReader(`{"text":"hello"}`))
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"comments.follow_duration_required"`) || !strings.Contains(rec.Body.String(), "7") {
		t.Fatalf("expected 403 follow_duration_required with days=7, got %d %s", rec.Code, rec.Body.String())
	}
	st.createErr = nil
}
