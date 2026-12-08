package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/markdown"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/ports"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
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
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message, Details: spec.Details}})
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

type fakeEscrow struct {
	mu       sync.Mutex
	balances map[string]int64
	escrows  map[string]ports.EscrowRecord
}

func (e *fakeEscrow) Hold(_ context.Context, in ports.EscrowHoldInput) (ports.EscrowRecord, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.balances[in.PayerAccountID] < in.Amount {
		return ports.EscrowRecord{}, errors.New("insufficient virtual coin balance")
	}
	e.balances[in.PayerAccountID] -= in.Amount
	rec := ports.EscrowRecord{EscrowID: in.EscrowID, PayerAccountID: in.PayerAccountID, Amount: in.Amount, Status: "held", Reason: in.Reason, RefKind: in.RefKind, RefID: in.RefID, CreatedAt: in.Now}
	e.escrows[in.EscrowID] = rec
	return rec, nil
}

func (e *fakeEscrow) Settle(_ context.Context, in ports.EscrowSettleInput) (ports.EscrowRecord, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	rec, ok := e.escrows[in.EscrowID]
	if !ok {
		return ports.EscrowRecord{}, errors.New("coin escrow not found")
	}
	if rec.Status != "held" {
		return ports.EscrowRecord{}, errors.New("coin escrow already settled")
	}
	for _, p := range in.Payouts {
		e.balances[p.RecipientAccountID] += p.Amount
	}
	rec.Status = "settled"
	rec.Payouts = in.Payouts
	rec.SettleIdempotencyKey = in.IdempotencyKey
	rec.SettledAt = in.Now
	e.escrows[in.EscrowID] = rec
	return rec, nil
}

func (e *fakeEscrow) Refund(_ context.Context, in ports.EscrowRefundInput) (ports.EscrowRecord, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	rec := e.escrows[in.EscrowID]
	e.balances[rec.PayerAccountID] += rec.Amount
	rec.Status = "refunded"
	rec.SettleIdempotencyKey = in.IdempotencyKey
	rec.SettledAt = in.Now
	e.escrows[in.EscrowID] = rec
	return rec, nil
}

func (e *fakeEscrow) GetEscrow(_ context.Context, escrowID string) (ports.EscrowRecord, bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	rec, ok := e.escrows[escrowID]
	return rec, ok, nil
}

type fakeJobs struct {
	mu       sync.Mutex
	enqueued []jobs.Request
	canceled []string
}

func (j *fakeJobs) Enqueue(_ context.Context, req jobs.Request) (string, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.enqueued = append(j.enqueued, req)
	return "job-qa-1", nil
}
func (j *fakeJobs) CancelByDedupe(_ context.Context, key string) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.canceled = append(j.canceled, key)
	return nil
}
func (j *fakeJobs) GetStatus(_ context.Context, _ string) (jobs.Record, bool, error) {
	return jobs.Record{}, false, nil
}

type fakeNotify struct {
	mu     sync.Mutex
	events []ports.NoticeEvent
}

func (n *fakeNotify) Notify(_ context.Context, ev ports.NoticeEvent) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.events = append(n.events, ev)
	return nil
}
func (n *fakeNotify) EnqueueFanout(_ context.Context, _ ports.FanoutEvent) error { return nil }

type fakeTopics struct {
	mu     sync.Mutex
	linked []string
}

func (t *fakeTopics) EnsureTopics(_ context.Context, _ []string, _ string, _ int64) (ports.TopicEnsureResult, error) {
	return ports.TopicEnsureResult{}, nil
}
func (t *fakeTopics) ExtractAndEnsure(_ context.Context, _, _ string, _ int64) (ports.TopicEnsureResult, error) {
	return ports.TopicEnsureResult{}, nil
}
func (t *fakeTopics) EnsureAndLinkWork(_ context.Context, names []string, kind, workID, _ string, _ int64, _ int64, _ int64) (ports.TopicEnsureResult, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.linked = append(t.linked, kind+":"+workID+":"+names[0])
	return ports.TopicEnsureResult{LinkedCount: len(names)}, nil
}

type fakeTags struct{}

func (fakeTags) CanonicalizeIDs(_ context.Context, ids []int64) ([]int64, error) {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id == 999 {
			out = append(out, 100) // synonym redirect 999 -> 100
		} else {
			out = append(out, id)
		}
	}
	return out, nil
}
func (fakeTags) ExpandQueryIDs(_ context.Context, ids []int64, _ bool) ([]int64, error) {
	return ids, nil
}
func (fakeTags) BatchCardsLocalized(_ context.Context, ids []int64, _ []string) (map[int64]ports.ResolvedTagCard, error) {
	out := map[int64]ports.ResolvedTagCard{}
	for _, id := range ids {
		out[id] = ports.ResolvedTagCard{TagID: id, CanonicalTagID: id, DefaultLocale: "en", DisplayName: "Tag"}
	}
	return out, nil
}

type fakeAccounts struct {
	byUID map[int64]ports.AccountSummary
}

func (a fakeAccounts) ByAccountID(_ context.Context, _ string) (ports.AccountSummary, bool, error) {
	return ports.AccountSummary{}, false, nil
}
func (a fakeAccounts) ByUID(_ context.Context, uid int64) (ports.AccountSummary, bool, error) {
	acc, ok := a.byUID[uid]
	return acc, ok, nil
}
func (a fakeAccounts) BatchByAccountIDs(_ context.Context, _ []string) (map[string]ports.AccountSummary, error) {
	return nil, nil
}
func (a fakeAccounts) BatchByUIDs(_ context.Context, _ []int64) (map[int64]ports.AccountSummary, error) {
	return nil, nil
}

type fakePrivacy struct {
	byAcct map[string]ports.InteractionPrivacy
}

func (p fakePrivacy) InteractionPrivacy(_ context.Context, accountID string) (ports.InteractionPrivacy, error) {
	return p.byAcct[accountID], nil
}

type fakeBlocking struct {
	blocked map[string]bool
}

func (b fakeBlocking) BlockRelations(_ context.Context, a, c string, _ int64) (bool, bool, bool, error) {
	return b.blocked[a+"->"+c], b.blocked[c+"->"+a], false, nil
}

type fakeContentPolicy struct {
	byViewer map[string]ports.BlockRuleSet
}

func (c fakeContentPolicy) ForAccount(_ context.Context, viewer string) (ports.BlockRuleSet, error) {
	return c.byViewer[viewer], nil
}
func (c fakeContentPolicy) TextFilter(_ context.Context, _ string) (func(string) bool, error) {
	return nil, nil
}

type fakeUpload struct{}

func (fakeUpload) SignDirectUpload(_ context.Context, owner, purpose, _ string, _ int64) (ports.DirectUploadGrant, error) {
	return ports.DirectUploadGrant{
		AssetKey:  purpose + "-" + owner + "-img",
		UploadURL: "https://upload.example.test/qa",
		Method:    http.MethodPut,
		ExpiresAt: time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC).UnixMilli(),
	}, nil
}

type spyAudit struct {
	events []audit.Event
}

func (a *spyAudit) Record(_ context.Context, ev audit.Event) error {
	a.events = append(a.events, ev)
	return nil
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func TestQAHTTPWorkflowEndToEnd(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.qa", store.Schema())
	st := &store.QAStore{Store: ds}

	guard := &fakeGuard{permOK: true}
	esc := &fakeEscrow{
		balances: map[string]int64{"asker-1": 200},
		escrows:  map[string]ports.EscrowRecord{},
	}
	jb := &fakeJobs{}
	nt := &fakeNotify{}
	tp := &fakeTopics{}
	aud := &spyAudit{}
	blockedAuthor := "asker-1"

	h := Handlers{
		Store:         st,
		Markdown:      markdown.New(),
		Guard:         guard,
		Responder:     stubResponder{},
		Escrow:        esc,
		Jobs:          jb,
		Notifications: nt,
		Topics:        tp,
		Tags:          fakeTags{},
		Accounts: fakeAccounts{byUID: map[int64]ports.AccountSummary{
			2002: {AccountID: "solver-2", UID: 2002},
			2003: {AccountID: "blocked-3", UID: 2003},
			2004: {AccountID: "private-4", UID: 2004},
		}},
		Privacy: fakePrivacy{byAcct: map[string]ports.InteractionPrivacy{
			"solver-2":  {AllowMention: "everyone"},
			"private-4": {AllowMention: "none"},
		}},
		Blocking: fakeBlocking{blocked: map[string]bool{"blocked-3->asker-1": true}},
		ContentPolicy: fakeContentPolicy{byViewer: map[string]ports.BlockRuleSet{
			"viewer-blocking-author": {Authors: []*string{&blockedAuthor}},
			"viewer-blocking-tag":    {Tags: []float64{100}},
		}},
		PurposeUpload: fakeUpload{},
		Audit:         aud,
		Clock:         fixedClock{t: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)},
	}

	routes := fakeRoutes{}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 20 {
		t.Fatalf("expected 20 routes, got %d", len(routes))
	}

	asker := &access.Principal{AccountID: "asker-1", UID: 1001}
	solver := &access.Principal{AccountID: "solver-2", UID: 2002}
	admin := &access.Principal{AccountID: "admin-9", UID: 9009}

	call := func(routeID, method, target string, pathVals map[string]string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, target, &buf)
		for k, v := range pathVals {
			req.SetPathValue(k, v)
		}
		rec := httptest.NewRecorder()
		routes[routeID].Handle.ServeHTTP(rec, req)
		return rec
	}

	// 1. Direct upload session for qa-image.
	guard.setViewer(asker)
	rec := call("POST /api/v1/questions/image-upload-sessions", http.MethodPost, "/api/v1/questions/image-upload-sessions", nil, map[string]any{"contentType": "image/webp"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload session status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 2. Insufficient coins fails cleanly with 409 qa.insufficient_coins.
	rec = call("POST /api/v1/questions", http.MethodPost, "/api/v1/questions", nil, map[string]any{
		"title":        "Too expensive bounty",
		"bodyMarkdown": "Need help",
		"bountyCoins":  500,
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 insufficient coins, got %d body=%s", rec.Code, rec.Body.String())
	}

	// 3. Create question with bounty=100, topic="Go", synonym tagId=999 -> canonicalized to 100!
	rec = call("POST /api/v1/questions", http.MethodPost, "/api/v1/questions", nil, map[string]any{
		"title":          "How to structure escrow sagas?",
		"bodyMarkdown":   "Use **idempotency keys** and `<script>alert(1)</script>`",
		"topics":         []string{"Go"},
		"tagIds":         []int64{999},
		"bountyCoins":    100,
		"bountyTTLHours": 48,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create question status=%d body=%s", rec.Code, rec.Body.String())
	}
	var qEnv struct {
		Data QuestionDetailDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &qEnv); err != nil {
		t.Fatal(err)
	}
	qid := qEnv.Data.QuestionID
	if qid == "" || qEnv.Data.BountyStatus != api.BountyStatusHeld || len(qEnv.Data.TagIDs) != 1 || qEnv.Data.TagIDs[0] != 100 {
		t.Fatalf("unexpected created question: %+v", qEnv.Data)
	}
	if len(tp.linked) != 1 || tp.linked[0] != "question:"+qid+":Go" {
		t.Fatalf("expected topic linked with kind question, got %+v", tp.linked)
	}

	// 4. Delete blocked while bounty is held.
	rec = call("DELETE /api/v1/questions/{questionId}", http.MethodDelete, "/api/v1/questions/"+qid, map[string]string{"questionId": qid}, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 when deleting held bounty question, got %d body=%s", rec.Code, rec.Body.String())
	}

	// 5. List questions filters blocked authors & blocked tags!
	guard.setViewer(&access.Principal{AccountID: "viewer-blocking-author", UID: 5001})
	rec = call("GET /api/v1/questions", http.MethodGet, "/api/v1/questions?bountyOnly=true&sort=bounty", nil, nil)
	var listEnv struct {
		Data []QuestionSummaryDTO `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &listEnv)
	if rec.Code != http.StatusOK || len(listEnv.Data) != 0 {
		t.Fatalf("expected blocked author filtered out: code=%d data=%+v", rec.Code, listEnv.Data)
	}

	guard.setViewer(&access.Principal{AccountID: "viewer-blocking-tag", UID: 5002})
	rec = call("GET /api/v1/questions", http.MethodGet, "/api/v1/questions?tagIds=100", nil, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &listEnv)
	if rec.Code != http.StatusOK || len(listEnv.Data) != 0 {
		t.Fatalf("expected blocked tag filtered out: code=%d data=%+v", rec.Code, listEnv.Data)
	}

	// 6. Supplement + Invitations (self, blocked, privacy denied, success, duplicate).
	guard.setViewer(asker)
	rec = call("POST /api/v1/questions/{questionId}/supplements", http.MethodPost, "/api/v1/questions/"+qid+"/supplements", map[string]string{"questionId": qid}, map[string]any{
		"bodyMarkdown": "Extra log snippet",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("supplement status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = call("POST /api/v1/questions/{questionId}/invitations", http.MethodPost, "/api/v1/questions/"+qid+"/invitations", map[string]string{"questionId": qid}, map[string]any{"inviteeUid": 1001})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 self-invite, got %d", rec.Code)
	}
	rec = call("POST /api/v1/questions/{questionId}/invitations", http.MethodPost, "/api/v1/questions/"+qid+"/invitations", map[string]string{"questionId": qid}, map[string]any{"inviteeUid": 2003})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 blocked invitee, got %d", rec.Code)
	}
	rec = call("POST /api/v1/questions/{questionId}/invitations", http.MethodPost, "/api/v1/questions/"+qid+"/invitations", map[string]string{"questionId": qid}, map[string]any{"inviteeUid": 2004})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 privacy denied invitee, got %d", rec.Code)
	}
	rec = call("POST /api/v1/questions/{questionId}/invitations", http.MethodPost, "/api/v1/questions/"+qid+"/invitations", map[string]string{"questionId": qid}, map[string]any{"inviteeUid": 2002, "message": "Please share insights"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 invitation, got %d body=%s", rec.Code, rec.Body.String())
	}
	rec = call("POST /api/v1/questions/{questionId}/invitations", http.MethodPost, "/api/v1/questions/"+qid+"/invitations", map[string]string{"questionId": qid}, map[string]any{"inviteeUid": 2002})
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 duplicate invitation, got %d", rec.Code)
	}

	// 7. Solver posts answer; second answer by same user returns 409 qa.answer_already_exists!
	guard.setViewer(solver)
	rec = call("POST /api/v1/questions/{questionId}/answers", http.MethodPost, "/api/v1/questions/"+qid+"/answers", map[string]string{"questionId": qid}, map[string]any{
		"bodyMarkdown":  "First version of answer",
		"changeSummary": "initial",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create answer status=%d body=%s", rec.Code, rec.Body.String())
	}
	var ansEnv struct {
		Data AnswerDTO `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ansEnv)
	aid := ansEnv.Data.AnswerID

	rec = call("POST /api/v1/questions/{questionId}/answers", http.MethodPost, "/api/v1/questions/"+qid+"/answers", map[string]string{"questionId": qid}, map[string]any{
		"bodyMarkdown": "Second active answer must conflict",
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 qa.answer_already_exists, got %d body=%s", rec.Code, rec.Body.String())
	}
	var errEnv transport.ErrorEnvelope
	_ = json.Unmarshal(rec.Body.Bytes(), &errEnv)
	if errEnv.Error.Code != "qa.answer_already_exists" {
		t.Fatalf("expected qa.answer_already_exists, got %q", errEnv.Error.Code)
	}

	// 8. Edit answer creates revision #2; GET revisions returns both!
	rec = call("PATCH /api/v1/answers/{answerId}", http.MethodPatch, "/api/v1/answers/"+aid, map[string]string{"answerId": aid}, map[string]any{
		"bodyMarkdown":  "Revised answer v2 with benchmarks",
		"changeSummary": "added benchmarks",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("patch answer status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = call("GET /api/v1/answers/{answerId}/revisions", http.MethodGet, "/api/v1/answers/"+aid+"/revisions", map[string]string{"answerId": aid}, nil)
	var revEnv struct {
		Data []AnswerRevisionDTO `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &revEnv)
	if rec.Code != http.StatusOK || len(revEnv.Data) != 2 || revEnv.Data[0].RevisionNumber != 2 {
		t.Fatalf("expected 2 revisions, got code=%d data=%+v", rec.Code, revEnv.Data)
	}

	// 9. Vote & unvote + admin collapse & uncollapse.
	guard.setViewer(asker)
	rec = call("PUT /api/v1/answers/{answerId}/vote", http.MethodPut, "/api/v1/answers/"+aid+"/vote", map[string]string{"answerId": aid}, map[string]any{"vote": "up"})
	if rec.Code != http.StatusOK {
		t.Fatalf("vote status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = call("DELETE /api/v1/answers/{answerId}/vote", http.MethodDelete, "/api/v1/answers/"+aid+"/vote", map[string]string{"answerId": aid}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("unvote status=%d body=%s", rec.Code, rec.Body.String())
	}

	guard.setViewer(admin)
	rec = call("PUT /api/v1/admin/answers/{answerId}/collapse", http.MethodPut, "/api/v1/admin/answers/"+aid+"/collapse", map[string]string{"answerId": aid}, map[string]any{"reason": "needs_review"})
	if rec.Code != http.StatusOK {
		t.Fatalf("admin collapse status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = call("DELETE /api/v1/admin/answers/{answerId}/collapse", http.MethodDelete, "/api/v1/admin/answers/"+aid+"/collapse", map[string]string{"answerId": aid}, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin uncollapse status=%d body=%s", rec.Code, rec.Body.String())
	}
	if len(aud.events) != 2 {
		t.Fatalf("expected 2 admin audit events, got %d", len(aud.events))
	}

	// 10. Author accepts solver's answer -> resolves question, settles 100 coins, cancels expiry job!
	guard.setViewer(asker)
	rec = call("POST /api/v1/questions/{questionId}/accept-answer", http.MethodPost, "/api/v1/questions/"+qid+"/accept-answer", map[string]string{"questionId": qid}, map[string]any{"answerId": aid})
	if rec.Code != http.StatusOK {
		t.Fatalf("accept answer status=%d body=%s", rec.Code, rec.Body.String())
	}
	if esc.balances["solver-2"] != 100 {
		t.Fatalf("expected solver-2 credited 100 coins, got %d", esc.balances["solver-2"])
	}
	if len(jb.canceled) != 1 || jb.canceled[0] != api.BountyExpireDedupeKey(qid) {
		t.Fatalf("expected expiry job canceled, got %+v", jb.canceled)
	}
}

func (e *fakeEscrow) ListEscrows(context.Context, string, string, string, int64, int) ([]ports.EscrowRecord, error) {
	return nil, nil
}
