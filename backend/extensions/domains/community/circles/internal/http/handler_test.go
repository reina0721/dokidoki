package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
)

type fakeRoutes map[string]transport.Route

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r; return nil }

type fakeGuard struct {
	mu     sync.RWMutex
	viewer *access.Principal
	permOK bool
}

func (g *fakeGuard) setViewer(p *access.Principal) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.viewer = p
}

func (g *fakeGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.RLock()
		v := g.viewer
		g.mu.RUnlock()
		next(w, r, v)
	}
}

func (g *fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.RLock()
		v := g.viewer
		g.mu.RUnlock()
		if v == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r, *v)
	}
}

func (g *fakeGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(next)
}

func (g *fakeGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.RLock()
		v := g.viewer
		ok := g.permOK
		g.mu.RUnlock()
		if v == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !ok {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next(w, r, *v)
	}
}

type stubResponder struct{}

func (stubResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	// Test recorder write never requires retry handling.
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}

func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	// Test recorder write never requires retry handling.
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}

func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Language", spec.Locale)
	w.WriteHeader(spec.Status)
	// Test recorder write never requires retry handling.
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{
		Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message, Details: spec.Details},
	})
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

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type fakeRuntimeCfg struct {
	mu  sync.Mutex
	raw []byte
}

func (c *fakeRuntimeCfg) set(raw string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.raw = []byte(raw)
}

func (c *fakeRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ns != "circles" || len(c.raw) == 0 {
		return nil, 0, false, nil
	}
	return c.raw, 1, true, nil
}

type fakeContentFilter struct{}

func (fakeContentFilter) Check(_ context.Context, text string) contentfilter.Decision {
	switch {
	case strings.Contains(text, "FORBIDDEN_WORD"):
		return contentfilter.Decision{Action: contentfilter.ActionReject, Sanitized: text, MatchedWords: []string{"FORBIDDEN_WORD"}}
	case strings.Contains(text, "MASK_ME"):
		return contentfilter.Decision{Action: contentfilter.ActionMask, Sanitized: strings.ReplaceAll(text, "MASK_ME", "***")}
	case strings.Contains(text, "SILENT_REVIEW"):
		return contentfilter.Decision{Action: contentfilter.ActionSilentQueue, Sanitized: text}
	default:
		return contentfilter.Decision{Action: contentfilter.ActionAllow, Sanitized: text}
	}
}

type fakePatternClassifier struct{}

func (fakePatternClassifier) Classify(p string) (bool, bool) {
	if strings.Contains(p, "(a+)+") {
		return true, false
	}
	return true, true
}

type fakeUploader struct{}

func (fakeUploader) SignDirectUpload(_ context.Context, owner, purpose, _ string, _ int64) (DirectUploadGrant, error) {
	return DirectUploadGrant{
		AssetKey:  purpose + "/" + owner + "/asset-1",
		UploadURL: "https://upload.example.test/put",
		Method:    http.MethodPut,
	}, nil
}

type fakeAudit struct {
	mu     sync.Mutex
	events []audit.Event
}

func (a *fakeAudit) Record(_ context.Context, e audit.Event) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, e)
	return nil
}

type testHarness struct {
	t      *testing.T
	mux    *http.ServeMux
	store  *memStore
	guard  *fakeGuard
	clock  *fakeClock
	cfg    *fakeRuntimeCfg
	audits *fakeAudit
}

func newTestHarness(t *testing.T) *testHarness {
	t.Helper()
	st := newMemStore()
	guard := &fakeGuard{permOK: true}
	clk := &fakeClock{t: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	cfg := &fakeRuntimeCfg{}
	aud := &fakeAudit{}
	h := Handlers{
		Store:         st,
		Guard:         guard,
		Responder:     stubResponder{},
		RuntimeCfg:    cfg,
		ContentFilter: fakeContentFilter{},
		Patterns:      fakePatternClassifier{},
		PurposeUpload: fakeUploader{},
		Audit:         aud,
		Clock:         clk,
	}
	routes := fakeRoutes{}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	for _, rt := range routes {
		mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	}
	return &testHarness{t: t, mux: mux, store: st, guard: guard, clock: clk, cfg: cfg, audits: aud}
}

func (th *testHarness) do(method, path string, body any) *httptest.ResponseRecorder {
	th.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			th.t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	th.mux.ServeHTTP(rec, req)
	return rec
}

func decodeData[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var env struct {
		Data T `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode response body %s: %v", rec.Body.String(), err)
	}
	return env.Data
}

func decodeErrorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var env transport.ErrorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode error body %s: %v", rec.Body.String(), err)
	}
	return env.Error.Code
}

func principal(id string, uid int64) *access.Principal {
	return &access.Principal{AccountID: id, UID: uid}
}

func TestCirclesCreationApprovalModesUploadAndBrowse(t *testing.T) {
	th := newTestHarness(t)
	owner := principal("acc-owner", 101)
	admin := principal("acc-site-admin", 1)

	// 1. Direct upload sessions for icon, banner, post-image
	th.guard.setViewer(owner)
	rec := th.do(http.MethodPost, "/api/v1/circles/media-upload-sessions", map[string]any{
		"purpose": "icon", "contentType": "image/png", "maxBytes": 1024,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload session icon: %d %s", rec.Code, rec.Body.String())
	}
	grant := decodeData[MediaUploadGrantDTO](t, rec)
	if !strings.HasPrefix(grant.AssetKey, api.PurposeCircleIcon+"/") {
		t.Fatalf("unexpected asset key: %+v", grant)
	}
	badUp := th.do(http.MethodPost, "/api/v1/circles/media-upload-sessions", map[string]any{"purpose": "bogus"})
	if badUp.Code != http.StatusUnprocessableEntity || decodeErrorCode(t, badUp) != "circles.invalid_purpose" {
		t.Fatalf("expected invalid_purpose, got %d %s", badUp.Code, badUp.Body.String())
	}

	// 2. Default runtimecfg creationApprovalMode="manual" -> pending circle -> site admin approve + static audit
	rec = th.do(http.MethodPost, "/api/v1/circles", map[string]any{
		"slug": "retro-synths", "name": "Retro Synths", "description": "FM & analog gear",
		"category": "music", "icon": grant.AssetKey, "joinMode": "open",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create manual circle: %d %s", rec.Code, rec.Body.String())
	}
	cManual := decodeData[CircleDetailDTO](t, rec)
	if cManual.Status != api.CircleStatusPending {
		t.Fatalf("expected pending status under manual mode, got %s", cManual.Status)
	}

	// Site admin lists pending and approves
	th.guard.setViewer(admin)
	pendingRec := th.do(http.MethodGet, "/api/v1/admin/circles/pending", nil)
	if pendingRec.Code != http.StatusOK || len(decodeData[[]CircleSummaryDTO](t, pendingRec)) != 1 {
		t.Fatalf("admin pending list: %d %s", pendingRec.Code, pendingRec.Body.String())
	}
	appRec := th.do(http.MethodPost, "/api/v1/admin/circles/"+cManual.CircleID+"/approve", nil)
	if appRec.Code != http.StatusOK || decodeData[CircleSummaryDTO](t, appRec).Status != api.CircleStatusActive {
		t.Fatalf("admin approve: %d %s", appRec.Code, appRec.Body.String())
	}
	if len(th.audits.events) != 1 || th.audits.events[0].Outcome != audit.Succeeded {
		t.Fatalf("expected static audit event for approval: %+v", th.audits.events)
	}

	// 3. Switch runtimecfg creationApprovalMode="auto" and maxCirclesPerUser=2 -> creates active immediately, rejects 3rd!
	th.cfg.set(`{"creationApprovalMode":"auto","maxCirclesPerUser":2}`)
	th.guard.setViewer(owner)
	recAuto := th.do(http.MethodPost, "/api/v1/circles", map[string]any{
		"slug": "pixel-art", "name": "Pixel Art", "description": "Sprites", "category": "art",
	})
	if recAuto.Code != http.StatusCreated || decodeData[CircleDetailDTO](t, recAuto).Status != api.CircleStatusActive {
		t.Fatalf("auto mode create: %d %s", recAuto.Code, recAuto.Body.String())
	}
	recLimit := th.do(http.MethodPost, "/api/v1/circles", map[string]any{
		"slug": "third-circle", "name": "Third", "category": "art",
	})
	if recLimit.Code != http.StatusForbidden || decodeErrorCode(t, recLimit) != "circles.limit_reached" {
		t.Fatalf("expected limit_reached, got %d %s", recLimit.Code, recLimit.Body.String())
	}

	// 4. Browse directory by category and search query
	listRec := th.do(http.MethodGet, "/api/v1/circles?category=music&q=synths&sort=popular", nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("listCircles: %d %s", listRec.Code, listRec.Body.String())
	}
	dir := decodeData[[]CircleSummaryDTO](t, listRec)
	if len(dir) != 1 || dir[0].Slug != "retro-synths" {
		t.Fatalf("unexpected browse results: %+v", dir)
	}

	// 5. Reject workflow with admin
	th.cfg.set(`{"creationApprovalMode":"manual","maxCirclesPerUser":5}`)
	recPend2 := th.do(http.MethodPost, "/api/v1/circles", map[string]any{
		"slug": "spam-group", "name": "Spam", "category": "misc",
	})
	cPend2 := decodeData[CircleDetailDTO](t, recPend2)
	th.guard.setViewer(admin)
	rejRec := th.do(http.MethodPost, "/api/v1/admin/circles/"+cPend2.CircleID+"/reject", map[string]any{"reason": "duplicate"})
	if rejRec.Code != http.StatusOK || decodeData[CircleSummaryDTO](t, rejRec).Status != api.CircleStatusRejected {
		t.Fatalf("admin reject: %d %s", rejRec.Code, rejRec.Body.String())
	}
}

func TestFourJoinModesAndPrivateVisibility(t *testing.T) {
	th := newTestHarness(t)
	th.cfg.set(`{"creationApprovalMode":"auto","maxCirclesPerUser":10}`)
	owner := principal("acc-owner", 10)
	u1 := principal("acc-u1", 11)
	u2 := principal("acc-u2", 12)
	th.guard.setViewer(owner)

	// Mode 1: Open
	cOpen := decodeData[CircleDetailDTO](t, th.do(http.MethodPost, "/api/v1/circles", map[string]any{
		"slug": "open-hub", "name": "Open Hub", "category": "general", "joinMode": "open",
	}))
	th.guard.setViewer(u1)
	if rec := th.do(http.MethodPost, "/api/v1/circles/"+cOpen.CircleID+"/join", nil); rec.Code != http.StatusOK {
		t.Fatalf("open join: %d %s", rec.Code, rec.Body.String())
	}
	// Owner cannot leave
	th.guard.setViewer(owner)
	if rec := th.do(http.MethodDelete, "/api/v1/circles/"+cOpen.CircleID+"/join", nil); rec.Code != http.StatusConflict {
		t.Fatalf("owner leave must 409, got %d %s", rec.Code, rec.Body.String())
	}
	// Member can leave
	th.guard.setViewer(u1)
	if rec := th.do(http.MethodDelete, "/api/v1/circles/"+cOpen.CircleID+"/join", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("member leave: %d %s", rec.Code, rec.Body.String())
	}

	// Mode 2: Quiz
	th.guard.setViewer(owner)
	ans0, ans1 := 1, 0
	cQuiz := decodeData[CircleDetailDTO](t, th.do(http.MethodPost, "/api/v1/circles", map[string]any{
		"slug": "quiz-club", "name": "Quiz Club", "category": "anime", "joinMode": "quiz",
		"quizPassScore": 2,
		"quizQuestions": []QuizQuestionDTO{
			{Prompt: "2+2?", Options: []string{"3", "4"}, CorrectIndex: &ans0},
			{Prompt: "Sky?", Options: []string{"Blue", "Green"}, CorrectIndex: &ans1},
		},
	}))
	// Non-member GET must hide correctIndex
	th.guard.setViewer(u1)
	getQ := decodeData[CircleDetailDTO](t, th.do(http.MethodGet, "/api/v1/circles/"+cQuiz.CircleID, nil))
	if len(getQ.QuizQuestions) != 2 || getQ.QuizQuestions[0].CorrectIndex != nil {
		t.Fatalf("quiz answers leaked to non-manager: %+v", getQ.QuizQuestions)
	}
	// Wrong answers fail
	failQuiz := th.do(http.MethodPost, "/api/v1/circles/"+cQuiz.CircleID+"/join", map[string]any{"answers": []int{0, 0}})
	if failQuiz.Code != http.StatusUnprocessableEntity || decodeErrorCode(t, failQuiz) != "circles.quiz_failed" {
		t.Fatalf("expected quiz_failed, got %d %s", failQuiz.Code, failQuiz.Body.String())
	}
	// Right answers join
	passQuiz := th.do(http.MethodPost, "/api/v1/circles/"+cQuiz.CircleID+"/join", map[string]any{"answers": []int{1, 0}})
	if passQuiz.Code != http.StatusOK || !decodeData[JoinCircleResultDTO](t, passQuiz).Joined {
		t.Fatalf("expected quiz join success, got %d %s", passQuiz.Code, passQuiz.Body.String())
	}

	// Mode 3: Application
	th.guard.setViewer(owner)
	cApp := decodeData[CircleDetailDTO](t, th.do(http.MethodPost, "/api/v1/circles", map[string]any{
		"slug": "app-guild", "name": "App Guild", "category": "dev", "joinMode": "application",
		"applicationPrompt": "Tell us your stack",
	}))
	th.guard.setViewer(u1)
	applyRec := th.do(http.MethodPost, "/api/v1/circles/"+cApp.CircleID+"/join", map[string]any{"message": "Go and Rust"})
	if applyRec.Code != http.StatusCreated {
		t.Fatalf("application submit: %d %s", applyRec.Code, applyRec.Body.String())
	}
	reqID := decodeData[JoinCircleResultDTO](t, applyRec).JoinRequest.RequestID
	// Duplicate pending application rejected
	if dup := th.do(http.MethodPost, "/api/v1/circles/"+cApp.CircleID+"/join", map[string]any{"message": "again"}); dup.Code != http.StatusConflict {
		t.Fatalf("duplicate application should 409, got %d", dup.Code)
	}
	// Owner approves request
	th.guard.setViewer(owner)
	if listR := th.do(http.MethodGet, "/api/v1/circles/"+cApp.CircleID+"/join-requests?status=pending", nil); listR.Code != http.StatusOK || len(decodeData[[]JoinRequestDTO](t, listR)) != 1 {
		t.Fatalf("list join requests: %d %s", listR.Code, listR.Body.String())
	}
	if appR := th.do(http.MethodPost, "/api/v1/circles/"+cApp.CircleID+"/join-requests/"+reqID+"/approve", map[string]any{"note": "welcome"}); appR.Code != http.StatusOK {
		t.Fatalf("approve join request: %d %s", appR.Code, appR.Body.String())
	}

	// Mode 4: Invite Private
	cPriv := decodeData[CircleDetailDTO](t, th.do(http.MethodPost, "/api/v1/circles", map[string]any{
		"slug": "secret-vault", "name": "Secret Vault", "category": "vip", "joinMode": "invite_private",
	}))
	inv := decodeData[InviteDTO](t, th.do(http.MethodPost, "/api/v1/circles/"+cPriv.CircleID+"/invites", map[string]any{
		"maxUses": 1, "expiresInHours": 24, "note": "single use",
	}))
	// Outsider cannot view private circle posts
	th.guard.setViewer(u1)
	if denied := th.do(http.MethodGet, "/api/v1/circles/"+cPriv.CircleID+"/posts", nil); denied.Code != http.StatusForbidden {
		t.Fatalf("private posts must 403 for outsider, got %d", denied.Code)
	}
	// u1 redeems single-use invite
	if okInv := th.do(http.MethodPost, "/api/v1/circles/"+cPriv.CircleID+"/join", map[string]any{"inviteCode": inv.Code}); okInv.Code != http.StatusOK {
		t.Fatalf("invite redeem u1: %d %s", okInv.Code, okInv.Body.String())
	}
	// u2 fails because maxUses=1 is exhausted
	th.guard.setViewer(u2)
	if exh := th.do(http.MethodPost, "/api/v1/circles/"+cPriv.CircleID+"/join", map[string]any{"inviteCode": inv.Code}); exh.Code != http.StatusUnprocessableEntity || decodeErrorCode(t, exh) != "circles.invalid_invite" {
		t.Fatalf("exhausted invite should fail, got %d %s", exh.Code, exh.Body.String())
	}
	// u1 checks GET /api/v1/me/circles (joined quiz, app, private = 3)
	th.guard.setViewer(u1)
	myCircles := decodeData[[]MyCircleDTO](t, th.do(http.MethodGet, "/api/v1/me/circles", nil))
	if len(myCircles) != 3 {
		t.Fatalf("expected 3 joined circles for u1, got %d", len(myCircles))
	}
}

func TestFlairsTemplateValidationDualModeListingAndBump(t *testing.T) {
	th := newTestHarness(t)
	th.cfg.set(`{"creationApprovalMode":"auto","maxFlairsPerCircle":2,"hotGravity":1.5}`)
	owner := principal("acc-owner", 20)
	member := principal("acc-member", 21)

	th.guard.setViewer(owner)
	c := decodeData[CircleDetailDTO](t, th.do(http.MethodPost, "/api/v1/circles", map[string]any{
		"slug": "gunpla", "name": "Gunpla Builders", "category": "hobby", "joinMode": "open",
	}))
	th.guard.setViewer(member)
	th.do(http.MethodPost, "/api/v1/circles/"+c.CircleID+"/join", nil)

	// Owner creates flair with unsafe regex -> rejected via patterncheck!
	th.guard.setViewer(owner)
	unsafeRec := th.do(http.MethodPost, "/api/v1/circles/"+c.CircleID+"/flairs", map[string]any{
		"name": "BadRegex",
		"templateFields": []TemplateFieldDTO{
			{Key: "kit", Label: "Kit", Type: "text", Pattern: "(a+)+$"},
		},
	})
	if unsafeRec.Code != http.StatusUnprocessableEntity || decodeErrorCode(t, unsafeRec) != "circles.invalid_template" {
		t.Fatalf("expected unsafe regex rejection, got %d %s", unsafeRec.Code, unsafeRec.Body.String())
	}

	// Create valid structured flair
	flr := decodeData[FlairDTO](t, th.do(http.MethodPost, "/api/v1/circles/"+c.CircleID+"/flairs", map[string]any{
		"name": "Build Log", "color": "#22cc88",
		"templateFields": []TemplateFieldDTO{
			{Key: "grade", Label: "Grade", Type: "select", Required: true, Options: []string{"HG", "RG", "MG", "PG"}},
			{Key: "scale", Label: "Scale", Type: "number", Required: true},
			{Key: "code", Label: "Code", Type: "text", Required: true, Pattern: `^[A-Z]+-\d+$`},
			{Key: "ref", Label: "Reference", Type: "url", Required: false},
		},
	}))
	// 2nd flair succeeds, 3rd hits maxFlairsPerCircle=2
	th.do(http.MethodPost, "/api/v1/circles/"+c.CircleID+"/flairs", map[string]any{"name": "Discussion"})
	if limitFlr := th.do(http.MethodPost, "/api/v1/circles/"+c.CircleID+"/flairs", map[string]any{"name": "Third"}); limitFlr.Code != http.StatusForbidden {
		t.Fatalf("expected flair limit 403, got %d", limitFlr.Code)
	}

	// Member creates post with invalid template values -> 422 template_validation_failed
	th.guard.setViewer(member)
	badPost := th.do(http.MethodPost, "/api/v1/circles/"+c.CircleID+"/posts", map[string]any{
		"flairId": flr.FlairID, "title": "My Build", "body": "Details",
		"templateValues": map[string]string{"grade": "INVALID", "scale": "nan", "code": "bad"},
	})
	if badPost.Code != http.StatusUnprocessableEntity || decodeErrorCode(t, badPost) != "circles.template_validation_failed" {
		t.Fatalf("expected template_validation_failed, got %d %s", badPost.Code, badPost.Body.String())
	}

	// Content filter reject & mask
	rejPost := th.do(http.MethodPost, "/api/v1/circles/"+c.CircleID+"/posts", map[string]any{
		"title": "Contains FORBIDDEN_WORD", "body": "blocked",
	})
	if rejPost.Code != http.StatusUnprocessableEntity || decodeErrorCode(t, rejPost) != "circles.content_blocked" {
		t.Fatalf("expected content_blocked, got %d %s", rejPost.Code, rejPost.Body.String())
	}

	// Create valid P1 (older) at T=0 with valid templateValues and masked text
	p1 := decodeData[PostDTO](t, th.do(http.MethodPost, "/api/v1/circles/"+c.CircleID+"/posts", map[string]any{
		"flairId": flr.FlairID, "title": "RX-78 MASK_ME", "body": "First build",
		"templateValues": map[string]string{"grade": "MG", "scale": "100", "code": "RX-78", "ref": "https://example.test/rx78"},
		"mediaKeys":      []string{"moment-image/acc-member/pic-1"},
	}))
	if p1.Title != "RX-78 ***" {
		t.Fatalf("expected contentfilter mask on title, got %q", p1.Title)
	}

	// Advance clock 1 hour, create P2 (newer)
	th.clock.advance(time.Hour)
	p2 := decodeData[PostDTO](t, th.do(http.MethodPost, "/api/v1/circles/"+c.CircleID+"/posts", map[string]any{
		"title": "Newer Post", "body": "Just posted",
	}))

	// sort=latest -> [P2, P1]
	latest := decodeData[[]PostDTO](t, th.do(http.MethodGet, "/api/v1/circles/"+c.CircleID+"/posts?sort=latest", nil))
	if len(latest) != 2 || latest[0].PostID != p2.PostID || latest[1].PostID != p1.PostID {
		t.Fatalf("expected latest [P2, P1], got %+v", latest)
	}

	// Advance clock 10 minutes, bump P1 with 5 replies -> last_replied=[P1,P2], hot=[P1,P2], latest still [P2,P1]!
	th.clock.advance(10 * time.Minute)
	bumpRec := th.do(http.MethodPost, "/api/v1/circle-posts/"+p1.PostID+"/bump", map[string]any{"replyDelta": 5})
	if bumpRec.Code != http.StatusOK || decodeData[PostDTO](t, bumpRec).ReplyCount != 5 {
		t.Fatalf("bump P1: %d %s", bumpRec.Code, bumpRec.Body.String())
	}
	byReplied := decodeData[[]PostDTO](t, th.do(http.MethodGet, "/api/v1/circles/"+c.CircleID+"/posts?sort=last_replied", nil))
	if byReplied[0].PostID != p1.PostID {
		t.Fatalf("expected last_replied to put bumped P1 first, got %s", byReplied[0].PostID)
	}
	byHot := decodeData[[]PostDTO](t, th.do(http.MethodGet, "/api/v1/circles/"+c.CircleID+"/posts?sort=hot", nil))
	if byHot[0].PostID != p1.PostID {
		t.Fatalf("expected hot sort to put high-reply P1 first, got %s", byHot[0].PostID)
	}
	byLatestAgain := decodeData[[]PostDTO](t, th.do(http.MethodGet, "/api/v1/circles/"+c.CircleID+"/posts?sort=latest", nil))
	if byLatestAgain[0].PostID != p2.PostID {
		t.Fatalf("expected latest sort to keep P2 first, got %s", byLatestAgain[0].PostID)
	}
}

func TestAutonomousGovernanceBansModLogsCheckinRanksAndEssence(t *testing.T) {
	th := newTestHarness(t)
	th.cfg.set(`{"creationApprovalMode":"auto","dailyCheckinBaseExp":10,"streakBonusExp":5,"maxStreakBonusDays":3}`)
	owner := principal("acc-owner", 30)
	admin := principal("acc-admin", 31)
	mod := principal("acc-mod", 32)
	user := principal("acc-user", 33)

	th.guard.setViewer(owner)
	c1 := decodeData[CircleDetailDTO](t, th.do(http.MethodPost, "/api/v1/circles", map[string]any{
		"slug": "mech-kb", "name": "Mech KB", "category": "tech", "joinMode": "open",
	}))
	c2 := decodeData[CircleDetailDTO](t, th.do(http.MethodPost, "/api/v1/circles", map[string]any{
		"slug": "other-circle", "name": "Other Circle", "category": "tech", "joinMode": "open",
	}))

	// Join everyone to c1, and user also to c2
	for _, u := range []*access.Principal{admin, mod, user} {
		th.guard.setViewer(u)
		th.do(http.MethodPost, "/api/v1/circles/"+c1.CircleID+"/join", nil)
	}
	th.guard.setViewer(user)
	th.do(http.MethodPost, "/api/v1/circles/"+c2.CircleID+"/join", nil)

	// 1. Role hierarchy: owner appoints admin -> admin appoints moderator -> admin CANNOT appoint another admin or touch owner!
	th.guard.setViewer(owner)
	if rec := th.do(http.MethodPut, "/api/v1/circles/"+c1.CircleID+"/members/31/role", map[string]any{"role": "admin", "reason": "co-lead"}); rec.Code != http.StatusOK {
		t.Fatalf("owner->admin: %d %s", rec.Code, rec.Body.String())
	}
	th.guard.setViewer(admin)
	if rec := th.do(http.MethodPut, "/api/v1/circles/"+c1.CircleID+"/members/32/role", map[string]any{"role": "moderator", "reason": "night watch"}); rec.Code != http.StatusOK {
		t.Fatalf("admin->mod: %d %s", rec.Code, rec.Body.String())
	}
	if bad := th.do(http.MethodPut, "/api/v1/circles/"+c1.CircleID+"/members/33/role", map[string]any{"role": "admin"}); bad.Code != http.StatusForbidden {
		t.Fatalf("admin promoting to admin must 403, got %d", bad.Code)
	}
	if bad := th.do(http.MethodPut, "/api/v1/circles/"+c1.CircleID+"/members/30/role", map[string]any{"role": "member"}); bad.Code != http.StatusForbidden {
		t.Fatalf("admin demoting owner must 403, got %d", bad.Code)
	}

	// 2. User publishes 2 posts in c1; moderator pins, marks essence (with category), locks, and removes one!
	th.guard.setViewer(user)
	pGuide := decodeData[PostDTO](t, th.do(http.MethodPost, "/api/v1/circles/"+c1.CircleID+"/posts", map[string]any{
		"title": "Wiring Guide", "body": "Step-by-step wiring handbook",
	}))
	pSpam := decodeData[PostDTO](t, th.do(http.MethodPost, "/api/v1/circles/"+c1.CircleID+"/posts", map[string]any{
		"title": "Off-topic Spam", "body": "buy stuff",
	}))

	th.guard.setViewer(mod)
	if rec := th.do(http.MethodPut, "/api/v1/circle-posts/"+pGuide.PostID+"/pin", map[string]any{"reason": "featured"}); rec.Code != http.StatusOK || !decodeData[PostDTO](t, rec).Pinned {
		t.Fatalf("pin: %d %s", rec.Code, rec.Body.String())
	}
	if rec := th.do(http.MethodPut, "/api/v1/circle-posts/"+pGuide.PostID+"/essence", map[string]any{"category": "tutorials", "reason": "wiki worthy"}); rec.Code != http.StatusOK || !decodeData[PostDTO](t, rec).Essence {
		t.Fatalf("essence: %d %s", rec.Code, rec.Body.String())
	}
	if rec := th.do(http.MethodPut, "/api/v1/circle-posts/"+pGuide.PostID+"/lock", map[string]any{"reason": "archived guide"}); rec.Code != http.StatusOK || !decodeData[PostDTO](t, rec).Locked {
		t.Fatalf("lock: %d %s", rec.Code, rec.Body.String())
	}
	// Locked post blocks bump & edit
	th.guard.setViewer(user)
	if rec := th.do(http.MethodPost, "/api/v1/circle-posts/"+pGuide.PostID+"/bump", nil); rec.Code != http.StatusConflict || decodeErrorCode(t, rec) != "circles.post_locked" {
		t.Fatalf("locked bump must 409 post_locked, got %d %s", rec.Code, rec.Body.String())
	}
	if rec := th.do(http.MethodPatch, "/api/v1/circle-posts/"+pGuide.PostID, map[string]any{"title": "edit"}); rec.Code != http.StatusConflict {
		t.Fatalf("locked edit must 409, got %d", rec.Code)
	}
	// Moderator removes spam post
	th.guard.setViewer(mod)
	if rec := th.do(http.MethodPost, "/api/v1/circle-posts/"+pSpam.PostID+"/remove", map[string]any{"reason": "off-topic"}); rec.Code != http.StatusNoContent {
		t.Fatalf("remove post: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Circle-local MUTE prevents posting in c1 ONLY, NOT in c2!
	if rec := th.do(http.MethodPost, "/api/v1/circles/"+c1.CircleID+"/bans", map[string]any{
		"targetUid": 33, "kind": "mute", "reason": "cool down", "durationHours": 12,
	}); rec.Code != http.StatusCreated {
		t.Fatalf("mute user: %d %s", rec.Code, rec.Body.String())
	}
	th.guard.setViewer(user)
	if denied := th.do(http.MethodPost, "/api/v1/circles/"+c1.CircleID+"/posts", map[string]any{"title": "Blocked", "body": "muted"}); denied.Code != http.StatusForbidden || decodeErrorCode(t, denied) != "circles.member_muted" {
		t.Fatalf("muted user must be blocked in c1, got %d %s", denied.Code, denied.Body.String())
	}
	if allowedOther := th.do(http.MethodPost, "/api/v1/circles/"+c2.CircleID+"/posts", map[string]any{"title": "Fine here", "body": "c2 unaffected"}); allowedOther.Code != http.StatusCreated {
		t.Fatalf("mute in c1 must NOT affect c2, got %d %s", allowedOther.Code, allowedOther.Body.String())
	}

	// 4. Circle-local BAN removes membership & blocks rejoin until unbanned!
	th.guard.setViewer(mod)
	// Moderator cannot ban admin (strict hierarchy!)
	if badBan := th.do(http.MethodPost, "/api/v1/circles/"+c1.CircleID+"/bans", map[string]any{"targetUid": 31, "kind": "ban"}); badBan.Code != http.StatusForbidden {
		t.Fatalf("mod banning admin must 403, got %d", badBan.Code)
	}
	if banRec := th.do(http.MethodPost, "/api/v1/circles/"+c1.CircleID+"/bans", map[string]any{"targetUid": 33, "kind": "ban", "reason": "repeat spam"}); banRec.Code != http.StatusCreated {
		t.Fatalf("ban user: %d %s", banRec.Code, banRec.Body.String())
	}
	th.guard.setViewer(user)
	if rejoin := th.do(http.MethodPost, "/api/v1/circles/"+c1.CircleID+"/join", nil); rejoin.Code != http.StatusForbidden || decodeErrorCode(t, rejoin) != "circles.member_banned" {
		t.Fatalf("banned user rejoin must 403 member_banned, got %d %s", rejoin.Code, rejoin.Body.String())
	}
	// List bans & lift ban -> user can rejoin
	th.guard.setViewer(mod)
	if bansList := th.do(http.MethodGet, "/api/v1/circles/"+c1.CircleID+"/bans", nil); bansList.Code != http.StatusOK || len(decodeData[[]BanDTO](t, bansList)) != 1 {
		t.Fatalf("list bans: %d %s", bansList.Code, bansList.Body.String())
	}
	if lift := th.do(http.MethodDelete, "/api/v1/circles/"+c1.CircleID+"/bans/33", nil); lift.Code != http.StatusNoContent {
		t.Fatalf("lift ban: %d %s", lift.Code, lift.Body.String())
	}
	th.guard.setViewer(user)
	if rejoinOK := th.do(http.MethodPost, "/api/v1/circles/"+c1.CircleID+"/join", nil); rejoinOK.Code != http.StatusOK {
		t.Fatalf("unbanned rejoin: %d %s", rejoinOK.Code, rejoinOK.Body.String())
	}

	// 5. Public moderation audit log captures ALL actions transparently even for anonymous viewer!
	th.guard.setViewer(nil)
	logsRec := th.do(http.MethodGet, "/api/v1/circles/"+c1.CircleID+"/mod-logs", nil)
	if logsRec.Code != http.StatusOK {
		t.Fatalf("public mod-logs: %d %s", logsRec.Code, logsRec.Body.String())
	}
	logs := decodeData[[]ModLogDTO](t, logsRec)
	// role_change x2 + pin + essence + lock + remove_post + mute + ban + unban = 9 logs
	if len(logs) != 9 {
		t.Fatalf("expected 9 immutable mod-log entries, got %d: %+v", len(logs), logs)
	}

	// 6. Custom rank ladder + idempotent daily check-in + streak EXP & auto-promotion!
	th.guard.setViewer(owner)
	customRanks := []RankTierDTO{
		{Level: 1, Title: "Cadet", MinExp: 0},
		{Level: 2, Title: "Pilot", MinExp: 20},
		{Level: 3, Title: "Ace", MinExp: 50},
	}
	if putR := th.do(http.MethodPut, "/api/v1/circles/"+c1.CircleID+"/ranks", map[string]any{"ranks": customRanks}); putR.Code != http.StatusOK {
		t.Fatalf("put ranks: %d %s", putR.Code, putR.Body.String())
	}
	gotRanks := decodeData[RankLadderDTO](t, th.do(http.MethodGet, "/api/v1/circles/"+c1.CircleID+"/ranks", nil))
	if !gotRanks.Customized || len(gotRanks.Ranks) != 3 || gotRanks.Ranks[1].Title != "Pilot" {
		t.Fatalf("get ranks: %+v", gotRanks)
	}

	// Day 1 check-in: 10 EXP (Cadet)
	th.guard.setViewer(user)
	ck1 := decodeData[CheckinResultDTO](t, th.do(http.MethodPost, "/api/v1/circles/"+c1.CircleID+"/check-in", nil))
	if ck1.AlreadyCheckedIn || ck1.ExpAwarded != 10 || ck1.TotalExp != 10 || ck1.StreakDays != 1 || ck1.RankLevel != 1 || ck1.RankTitle != "Cadet" || ck1.Promoted {
		t.Fatalf("day 1 checkin unexpected: %+v", ck1)
	}
	// Repeat Day 1 check-in -> idempotent!
	ck1Dup := decodeData[CheckinResultDTO](t, th.do(http.MethodPost, "/api/v1/circles/"+c1.CircleID+"/check-in", nil))
	if !ck1Dup.AlreadyCheckedIn || ck1Dup.ExpAwarded != 0 || ck1Dup.TotalExp != 10 || ck1Dup.TotalCheckins != 1 {
		t.Fatalf("duplicate same-day checkin must be idempotent: %+v", ck1Dup)
	}
	// Day 2 check-in: 10 + 1*5 = 15 EXP -> Total 25 -> auto-promotes to Level 2 "Pilot"!
	th.clock.advance(24 * time.Hour)
	ck2 := decodeData[CheckinResultDTO](t, th.do(http.MethodPost, "/api/v1/circles/"+c1.CircleID+"/check-in", nil))
	if ck2.AlreadyCheckedIn || ck2.ExpAwarded != 15 || ck2.TotalExp != 25 || ck2.StreakDays != 2 || ck2.RankLevel != 2 || ck2.RankTitle != "Pilot" || !ck2.Promoted {
		t.Fatalf("day 2 checkin promotion unexpected: %+v", ck2)
	}
	// Skip Day 3, check in Day 4 -> streak resets to 1, awards base 10 EXP
	th.clock.advance(48 * time.Hour)
	ck4 := decodeData[CheckinResultDTO](t, th.do(http.MethodPost, "/api/v1/circles/"+c1.CircleID+"/check-in", nil))
	if ck4.StreakDays != 1 || ck4.ExpAwarded != 10 || ck4.TotalExp != 35 || ck4.TotalCheckins != 3 {
		t.Fatalf("day 4 streak reset unexpected: %+v", ck4)
	}

	// 7. Essence knowledge base aggregation
	th.guard.setViewer(nil)
	essRec := th.do(http.MethodGet, "/api/v1/circles/"+c1.CircleID+"/essence?category=tutorials", nil)
	if essRec.Code != http.StatusOK {
		t.Fatalf("list essence: %d %s", essRec.Code, essRec.Body.String())
	}
	ess := decodeData[EssenceLibraryDTO](t, essRec)
	if len(ess.Items) != 1 || ess.Items[0].PostID != pGuide.PostID || len(ess.Categories) != 1 || ess.Categories[0] != "tutorials" {
		t.Fatalf("unexpected essence library: %+v", ess)
	}
}

type fakeTagResolver struct {
	canon  map[int64]int64
	expand map[int64][]int64
}

func (f fakeTagResolver) CanonicalizeIDs(_ context.Context, ids []int64) ([]int64, error) {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if c, ok := f.canon[id]; ok {
			out = append(out, c)
		} else {
			out = append(out, id)
		}
	}
	return out, nil
}

func (f fakeTagResolver) ExpandQueryIDs(_ context.Context, ids []int64, _ bool) ([]int64, error) {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if ex, ok := f.expand[id]; ok {
			out = append(out, ex...)
		} else {
			out = append(out, id)
		}
	}
	return out, nil
}

func (f fakeTagResolver) BatchCardsLocalized(_ context.Context, _ []int64, _ []string) (map[int64]ResolvedTagCard, error) {
	return map[int64]ResolvedTagCard{}, nil
}

type fakeContentPolicy struct {
	rules map[string]BlockRuleSet
}

func (f fakeContentPolicy) ForAccount(_ context.Context, accountID string) (BlockRuleSet, error) {
	return f.rules[accountID], nil
}

func (f fakeContentPolicy) TextFilter(_ context.Context, _ string) (func(string) bool, error) {
	return nil, nil
}

func TestCirclesTagCanonicalizationAndTagBlocking(t *testing.T) {
	st := newMemStore()
	guard := &fakeGuard{permOK: true}
	clk := &fakeClock{t: time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)}
	cfg := &fakeRuntimeCfg{}
	cfg.set(`{"creationApprovalMode":"auto"}`)

	blockedAuthor := "acc-blocked-author"
	h := Handlers{
		Store:      st,
		Guard:      guard,
		Responder:  stubResponder{},
		RuntimeCfg: cfg,
		Tags: fakeTagResolver{
			canon:  map[int64]int64{88: 100},
			expand: map[int64][]int64{500: {500, 501}},
		},
		ContentPolicy: fakeContentPolicy{rules: map[string]BlockRuleSet{
			"acc-viewer": {
				Viewer:  "acc-viewer",
				Authors: []*string{&blockedAuthor},
				Tags:    []float64{500},
			},
		}},
		Clock: clk,
	}
	routes := fakeRoutes{}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	for _, rt := range routes {
		mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	}
	th := &testHarness{t: t, mux: mux, store: st, guard: guard, clock: clk, cfg: cfg}

	owner := principal("acc-owner", 101)
	authorBlocked := principal(blockedAuthor, 102)
	viewer := principal("acc-viewer", 103)

	th.guard.setViewer(owner)
	c := decodeData[CircleDetailDTO](t, th.do(http.MethodPost, "/api/v1/circles", map[string]any{
		"slug": "tags-hub", "name": "Tags Hub", "category": "tech", "joinMode": "open",
	}))
	th.guard.setViewer(authorBlocked)
	th.do(http.MethodPost, "/api/v1/circles/"+c.CircleID+"/join", nil)

	// 1. Create post with alias tagId 88 -> canonicalizes & deduplicates to [100, 200]
	th.guard.setViewer(owner)
	recClean := th.do(http.MethodPost, "/api/v1/circles/"+c.CircleID+"/posts", map[string]any{
		"title": "Clean Canon Post", "body": "Structured tags test", "tagIds": []int64{88, 100, 200},
	})
	if recClean.Code != http.StatusCreated {
		t.Fatalf("create clean post: %d %s", recClean.Code, recClean.Body.String())
	}
	pClean := decodeData[PostDTO](t, recClean)
	if len(pClean.TagIDs) != 2 || pClean.TagIDs[0] != 100 || pClean.TagIDs[1] != 200 {
		t.Fatalf("expected canonicalized tagIds [100 200], got %+v", pClean.TagIDs)
	}

	// Update post tagIds via PATCH (88 -> 100)
	recPatch := th.do(http.MethodPatch, "/api/v1/circle-posts/"+pClean.PostID, map[string]any{
		"tagIds": []int64{88, 300},
	})
	if recPatch.Code != http.StatusOK {
		t.Fatalf("patch post tagIds: %d %s", recPatch.Code, recPatch.Body.String())
	}
	pPatched := decodeData[PostDTO](t, recPatch)
	if len(pPatched.TagIDs) != 2 || pPatched.TagIDs[0] != 100 || pPatched.TagIDs[1] != 300 {
		t.Fatalf("expected updated canonical tagIds [100 300], got %+v", pPatched.TagIDs)
	}

	// Reject non-positive tagIds
	recInvalid := th.do(http.MethodPost, "/api/v1/circles/"+c.CircleID+"/posts", map[string]any{
		"title": "Bad Tag", "body": "Nope", "tagIds": []int64{0},
	})
	if recInvalid.Code != http.StatusUnprocessableEntity || decodeErrorCode(t, recInvalid) != "circles.invalid_input" {
		t.Fatalf("expected 422 circles.invalid_input, got %d %s", recInvalid.Code, recInvalid.Body.String())
	}

	// 2. Create post with blocked tag synonym 501 and post by blocked author, mark all essence
	pBlockedTag := decodeData[PostDTO](t, th.do(http.MethodPost, "/api/v1/circles/"+c.CircleID+"/posts", map[string]any{
		"title": "Spoiler Post", "body": "Contains spoiler tag", "tagIds": []int64{501},
	}))
	th.guard.setViewer(authorBlocked)
	pBlockedAuth := decodeData[PostDTO](t, th.do(http.MethodPost, "/api/v1/circles/"+c.CircleID+"/posts", map[string]any{
		"title": "Muted Author Post", "body": "From blocked author", "tagIds": []int64{100},
	}))
	th.guard.setViewer(owner)
	for _, pid := range []string{pClean.PostID, pBlockedTag.PostID, pBlockedAuth.PostID} {
		if rec := th.do(http.MethodPut, "/api/v1/circle-posts/"+pid+"/essence", map[string]any{"category": "guides"}); rec.Code != http.StatusOK {
			t.Fatalf("mark essence %s: %d %s", pid, rec.Code, rec.Body.String())
		}
	}

	// 3. Viewer with content-policy sees only clean post in both /posts and /essence; guest sees all 3
	th.guard.setViewer(viewer)
	listFiltered := decodeData[[]PostDTO](t, th.do(http.MethodGet, "/api/v1/circles/"+c.CircleID+"/posts", nil))
	if len(listFiltered) != 1 || listFiltered[0].PostID != pClean.PostID {
		t.Fatalf("expected only clean post after tag+author blocking, got %+v", listFiltered)
	}
	essFiltered := decodeData[EssenceLibraryDTO](t, th.do(http.MethodGet, "/api/v1/circles/"+c.CircleID+"/essence", nil))
	if len(essFiltered.Items) != 1 || essFiltered.Items[0].PostID != pClean.PostID {
		t.Fatalf("expected only clean essence post after tag+author blocking, got %+v", essFiltered.Items)
	}

	th.guard.setViewer(nil)
	listGuest := decodeData[[]PostDTO](t, th.do(http.MethodGet, "/api/v1/circles/"+c.CircleID+"/posts", nil))
	if len(listGuest) != 3 {
		t.Fatalf("expected guest to see all 3 posts, got %d", len(listGuest))
	}
}
