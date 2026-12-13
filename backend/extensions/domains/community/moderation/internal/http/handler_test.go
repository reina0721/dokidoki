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
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
)

type fakeRoutes map[string]transport.Route

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r; return nil }

type fakeGuard struct {
	mu     sync.RWMutex
	viewer *access.Principal
	permOK bool
}

func (g *fakeGuard) setViewer(p *access.Principal, permOK bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.viewer = p
	g.permOK = permOK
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

type fakeResponder struct{}

func (fakeResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}

func (fakeResponder) Created(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}

func (fakeResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (fakeResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{
		Error: transport.ErrorBody{
			Code:    spec.Code,
			Message: spec.Message,
			Params:  spec.Params,
			Details: spec.Details,
		},
	})
}

func (r fakeResponder) Decode(w http.ResponseWriter, req *http.Request, dst any) bool {
	dec := json.NewDecoder(req.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		r.Error(w, req, transport.ErrorSpec{Status: http.StatusBadRequest, Code: "http.invalid_json", Message: "invalid json"})
		return false
	}
	return true
}

type fakeClock struct{ now time.Time }

func (f fakeClock) Now() time.Time { return f.now }

type fakeAccounts map[int64]AccountSummary

func (a fakeAccounts) ByAccountID(_ context.Context, id string) (AccountSummary, bool, error) {
	for _, s := range a {
		if s.AccountID == id {
			return s, true, nil
		}
	}
	return AccountSummary{}, false, nil
}
func (a fakeAccounts) ByUID(_ context.Context, uid int64) (AccountSummary, bool, error) {
	s, ok := a[uid]
	return s, ok, nil
}
func (a fakeAccounts) BatchByAccountIDs(_ context.Context, _ []string) (map[string]AccountSummary, error) {
	return nil, nil
}
func (a fakeAccounts) BatchByUIDs(_ context.Context, _ []int64) (map[int64]AccountSummary, error) {
	return nil, nil
}

// stubEngine exercises HTTP decoding, validation, routing, error mapping, and DTO scrubbing.
type stubEngine struct {
	leaseTakenBy string
}

func (s *stubEngine) ListSensitiveWords(_ context.Context, _ api.SensitiveWordQuery) ([]api.SensitiveWord, int64, error) {
	return []api.SensitiveWord{{WordID: "w-1", Word: "bad", Tier: api.TierReject, Enabled: true}}, 1, nil
}
func (s *stubEngine) AddSensitiveWord(_ context.Context, in api.SensitiveWordInput) (api.SensitiveWord, error) {
	return api.SensitiveWord{WordID: "w-new", Word: in.Word, Tier: in.Tier, Enabled: true}, nil
}
func (s *stubEngine) ImportSensitiveWords(_ context.Context, items []api.SensitiveWordInput) (int, int, error) {
	return len(items), 0, nil
}
func (s *stubEngine) UpdateSensitiveWord(_ context.Context, id string, _ api.SensitiveWordPatch) (api.SensitiveWord, error) {
	return api.SensitiveWord{WordID: id, Word: "bad", Tier: api.TierMask, Enabled: true}, nil
}
func (s *stubEngine) DeleteSensitiveWord(_ context.Context, _, _ string) error { return nil }
func (s *stubEngine) DryRunSensitiveWords(_ context.Context, text string) (api.SensitiveWordDryRun, error) {
	return api.SensitiveWordDryRun{Original: text, Normalized: "bad", EffectiveTier: api.TierReject, Sanitized: text, MatchedWords: []string{"bad"}, Categories: []string{"abuse"}}, nil
}
func (s *stubEngine) ReloadSensitiveWords(_ context.Context) error { return nil }

func (s *stubEngine) SubmitReport(_ context.Context, in api.SubmitReportInput) (api.SubmitReportOutcome, error) {
	return api.SubmitReportOutcome{
		Report: api.UserReport{ReportID: "rep-1", CaseID: "case-1", ReporterAccountID: in.ReporterAccountID, TargetType: in.TargetType, TargetID: in.TargetID, ReasonCategory: in.ReasonCategory},
		Case:   api.ModerationCase{CaseID: "case-1", Status: api.CaseStatusOpen},
	}, nil
}
func (s *stubEngine) ListMyReports(_ context.Context, _, _ string, _, _ int) ([]api.UserReportWithReceipt, int64, error) {
	return []api.UserReportWithReceipt{{Report: api.UserReport{ReportID: "rep-1"}, CaseStatus: api.CaseStatusOpen}}, 1, nil
}
func (s *stubEngine) ListCases(_ context.Context, _ api.CaseQuery) ([]api.ModerationCase, int64, error) {
	return []api.ModerationCase{{CaseID: "case-1", Status: api.CaseStatusOpen, PriorityScore: 40, Snapshot: content.ModerationSnapshot{TargetType: "comment", TargetID: "c-1"}}}, 1, nil
}
func (s *stubEngine) GetCaseDetail(_ context.Context, caseID string) (api.CaseDetail, error) {
	return api.CaseDetail{Case: api.ModerationCase{CaseID: caseID, Status: api.CaseStatusOpen}}, nil
}
func (s *stubEngine) ClaimCase(_ context.Context, caseID, reviewerID string, _ int64) (api.ModerationCase, error) {
	if s.leaseTakenBy != "" && s.leaseTakenBy != reviewerID {
		return api.ModerationCase{}, api.ErrLeaseConflict
	}
	s.leaseTakenBy = reviewerID
	return api.ModerationCase{CaseID: caseID, Status: api.CaseStatusInReview, LeasedBy: reviewerID}, nil
}
func (s *stubEngine) ReleaseCase(_ context.Context, caseID, _ string, _ int64) (api.ModerationCase, error) {
	s.leaseTakenBy = ""
	return api.ModerationCase{CaseID: caseID, Status: api.CaseStatusOpen}, nil
}
func (s *stubEngine) ResolveCase(_ context.Context, in api.ResolveCaseInput) (api.ModerationCase, error) {
	return api.ModerationCase{CaseID: in.CaseID, Status: api.CaseStatusResolved, Decision: in.Decision}, nil
}
func (s *stubEngine) BatchResolveCases(_ context.Context, ids []string, _ api.ResolveCaseInput) (api.BatchResolveOutcome, error) {
	return api.BatchResolveOutcome{Succeeded: []api.ModerationCase{{CaseID: ids[0], Status: api.CaseStatusResolved}}}, nil
}
func (s *stubEngine) DrawQASamples(_ context.Context, _ string, _ *float64, _ int, _ string, _ int64) ([]api.QASample, error) {
	return []api.QASample{{SampleID: "qa-1", CaseID: "case-1", Status: api.QAStatusPending}}, nil
}
func (s *stubEngine) ListQASamples(_ context.Context, _ api.QASampleQuery) ([]api.QASample, int64, api.ReviewerQAStats, error) {
	return []api.QASample{{SampleID: "qa-1", Status: api.QAStatusPending}}, 1, api.ReviewerQAStats{TotalSamples: 1}, nil
}
func (s *stubEngine) ReviewQASample(_ context.Context, sampleID, _, verdict, _ string, _ int64) (api.QASample, api.ReviewerQAStats, error) {
	return api.QASample{SampleID: sampleID, Status: api.QAStatusReviewed, Verdict: verdict}, api.ReviewerQAStats{TotalSamples: 1, ReviewedCount: 1, AccurateCount: 1, AccuracyRate: 1}, nil
}
func (s *stubEngine) SetCapabilityRestriction(_ context.Context, in api.SetCapabilityRestrictionInput) (api.CapabilityRestriction, *api.PenaltyNotice, error) {
	return api.CapabilityRestriction{RestrictionID: "r-1", AccountID: in.AccountID, UID: in.UID, Capability: in.Capability, Reason: in.Reason}, nil, nil
}
func (s *stubEngine) RevokeCapabilityRestriction(_ context.Context, _, _, _ string, _ int64) error {
	return nil
}
func (s *stubEngine) ListCapabilityRestrictions(_ context.Context, accountID string, _ bool, _ int64) ([]api.CapabilityRestriction, error) {
	return []api.CapabilityRestriction{{RestrictionID: "r-1", AccountID: accountID, Capability: api.CapDanmaku, Reason: "spam"}}, nil
}
func (s *stubEngine) CheckCapability(_ context.Context, _, _ string, _ int64) (bool, string, *int64, error) {
	return true, "", nil, nil
}
func (s *stubEngine) GetCreditScoreStatus(_ context.Context, accountID string, uid int64, _ int64) (api.CreditScoreStatus, error) {
	return api.CreditScoreStatus{AccountID: accountID, UID: uid, Score: 95, MinScore: 0, MaxScore: 100, Standing: "excellent"}, nil
}
func (s *stubEngine) ListCreditLedger(_ context.Context, _ string, _, _ int) ([]api.CreditLedgerEntry, int64, error) {
	return []api.CreditLedgerEntry{{LedgerID: "l-1", Delta: -5, BalanceAfter: 95}}, 1, nil
}
func (s *stubEngine) AdjustCreditScore(_ context.Context, in api.AdjustCreditInput) (api.CreditScore, api.CreditLedgerEntry, *api.PenaltyNotice, error) {
	return api.CreditScore{AccountID: in.AccountID, UID: in.UID, Score: 90}, api.CreditLedgerEntry{LedgerID: "l-2", Delta: in.Delta, BalanceAfter: 90}, nil, nil
}
func (s *stubEngine) ListMyPenalties(_ context.Context, _ string, _, _ int) ([]api.PenaltyNotice, int64, error) {
	return []api.PenaltyNotice{{PenaltyID: "p-1", Reason: "clause 1", Status: api.PenaltyStatusActive}}, 1, nil
}
func (s *stubEngine) SubmitAppeal(_ context.Context, in api.SubmitAppealInput) (api.ModerationAppeal, error) {
	return api.ModerationAppeal{AppealID: "a-1", PenaltyID: in.PenaltyID, Statement: in.Statement, Status: api.AppealStatusPending}, nil
}
func (s *stubEngine) ListMyAppeals(_ context.Context, _ string, _, _ int) ([]api.ModerationAppeal, int64, error) {
	return []api.ModerationAppeal{{AppealID: "a-1", Status: api.AppealStatusPending}}, 1, nil
}
func (s *stubEngine) ListAdminAppeals(_ context.Context, _ string, _, _ int) ([]api.ModerationAppeal, int64, error) {
	return []api.ModerationAppeal{{AppealID: "a-1", Status: api.AppealStatusPending}}, 1, nil
}
func (s *stubEngine) ResolveAppeal(_ context.Context, in api.ResolveAppealInput) (api.ModerationAppeal, error) {
	return api.ModerationAppeal{AppealID: in.AppealID, Status: api.AppealStatusApproved}, nil
}
func (s *stubEngine) GetMonthlyTransparency(_ context.Context, month string) (api.MonthlyTransparencyReport, error) {
	return api.MonthlyTransparencyReport{
		Month:                              month,
		TotalReports:                       42,
		ResolvedCases:                      30,
		ResolvedByCategory:                 map[string]int64{"spam": 20},
		ResolvedByDecision:                 map[string]int64{"remove_content": 15},
		CapabilityRestrictionsByCapability: map[string]int64{"danmaku": 4},
	}, nil
}
func (s *stubEngine) ApplyJury(_ context.Context, accountID string, uid int64, _ int64) (api.JuryStatusSummary, error) {
	return api.JuryStatusSummary{Eligible: true, CurrentCreditScore: 100, MinCreditScore: 90, Member: &api.JuryMember{AccountID: accountID, UID: uid, Status: api.JuryMemberActive}}, nil
}
func (s *stubEngine) GetJuryStatus(_ context.Context, _ string, _ int64, _ int64) (api.JuryStatusSummary, error) {
	return api.JuryStatusSummary{Eligible: true, CurrentCreditScore: 100, MinCreditScore: 90}, nil
}
func (s *stubEngine) CreateJuryCase(_ context.Context, _ api.CreateJuryCaseInput) (api.JuryCase, error) {
	return api.JuryCase{
		JuryCaseID:       "jc-1",
		TargetType:       "comment",
		SubjectAccountID: "secret-author-uuid",
		ScrubbedBody:     "Scrubbed anonymous comment text",
		Status:           api.JuryCaseOpen,
	}, nil
}
func (s *stubEngine) NextJuryCase(_ context.Context, _ string, _ int64, _ int64) (*api.JuryCase, error) {
	jc := api.JuryCase{
		JuryCaseID:       "jc-1",
		TargetType:       "comment",
		SubjectAccountID: "secret-author-uuid",
		ScrubbedBody:     "Scrubbed anonymous comment text",
		Status:           api.JuryCaseOpen,
	}
	return &jc, nil
}
func (s *stubEngine) VoteJuryCase(_ context.Context, in api.CastJuryVoteInput) (api.CastJuryVoteOutcome, error) {
	return api.CastJuryVoteOutcome{
		Vote: api.JuryVote{VoteID: "jv-1", Verdict: in.Verdict},
		Case: api.JuryCase{JuryCaseID: in.JuryCaseID, Status: api.JuryCaseOpen, TotalVotes: 1},
	}, nil
}
func (s *stubEngine) CreateCommunityNote(_ context.Context, in api.CreateCommunityNoteInput) (api.CommunityNote, error) {
	return api.CommunityNote{NoteID: "cn-1", TargetType: in.TargetType, TargetRef: in.TargetRef, Summary: in.Summary, Status: api.NoteStatusNeedsMoreRatings}, nil
}
func (s *stubEngine) ListCommunityNotes(_ context.Context, targetType, targetRef string, _ bool) ([]api.CommunityNote, error) {
	return []api.CommunityNote{{NoteID: "cn-1", TargetType: targetType, TargetRef: targetRef, Status: api.NoteStatusHelpful}}, nil
}
func (s *stubEngine) RateCommunityNote(_ context.Context, in api.RateCommunityNoteInput) (api.RateCommunityNoteOutcome, error) {
	return api.RateCommunityNoteOutcome{
		Rating: api.CommunityNoteRating{RatingID: "nr-1", Helpfulness: in.Helpfulness},
		Note:   api.CommunityNote{NoteID: in.NoteID, Status: api.NoteStatusHelpful},
	}, nil
}

func TestHTTPHandlersAcrossAllSevenModerationFeatures(t *testing.T) {
	routes := fakeRoutes{}
	guard := &fakeGuard{}
	eng := &stubEngine{}
	h := Handlers{
		Engine:    eng,
		Accounts:  fakeAccounts{1001: {AccountID: "acc-1001", UID: 1001}},
		Guard:     guard,
		Responder: fakeResponder{},
		Clock:     fakeClock{now: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)},
	}
	if err := h.Register(routes); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if len(routes) != 38 {
		t.Fatalf("expected 38 routes registered, got %d", len(routes))
	}

	doReq := func(routeID, method, target string, body string, pathVals map[string]string) *httptest.ResponseRecorder {
		rt, ok := routes[routeID]
		if !ok {
			t.Fatalf("missing route %s", routeID)
		}
		req := httptest.NewRequest(method, target, bytes.NewBufferString(body))
		for k, v := range pathVals {
			req.SetPathValue(k, v)
		}
		rec := httptest.NewRecorder()
		rt.Handle.ServeHTTP(rec, req)
		return rec
	}

	admin := &access.Principal{AccountID: "admin-1", UID: 1}
	admin2 := &access.Principal{AccountID: "admin-2", UID: 2}
	user := &access.Principal{AccountID: "user-1", UID: 1001}

	// 1. Sensitive word dry-run test
	guard.setViewer(admin, true)
	rec := doReq("POST /api/v1/admin/moderation/sensitive-words/test", http.MethodPost, "/api/v1/admin/moderation/sensitive-words/test", `{"text":"b.a.d"}`, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"effectiveTier":"reject"`) {
		t.Fatalf("sensitive word dry-run failed: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 2. Lease collision returns 409 moderation.lease_conflict
	rec = doReq("POST /api/v1/admin/moderation/cases/{caseId}/claim", http.MethodPost, "/api/v1/admin/moderation/cases/case-1/claim", ``, map[string]string{"caseId": "case-1"})
	if rec.Code != http.StatusOK {
		t.Fatalf("claim 1 failed: %d %s", rec.Code, rec.Body.String())
	}
	guard.setViewer(admin2, true)
	rec = doReq("POST /api/v1/admin/moderation/cases/{caseId}/claim", http.MethodPost, "/api/v1/admin/moderation/cases/case-1/claim", ``, map[string]string{"caseId": "case-1"})
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"code":"moderation.lease_conflict"`) {
		t.Fatalf("expected 409 lease_conflict, got %d %s", rec.Code, rec.Body.String())
	}

	// 4. Capability restriction PUT resolves UID via AccountDirectory
	guard.setViewer(admin, true)
	rec = doReq("PUT /api/v1/admin/users/{uid}/capability-restrictions", http.MethodPut, "/api/v1/admin/users/1001/capability-restrictions", `{"capability":"danmaku","reason":"flood","durationSeconds":300}`, map[string]string{"uid": "1001"})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"accountId":"acc-1001"`) {
		t.Fatalf("PUT capability restriction failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doReq("PUT /api/v1/admin/users/{uid}/capability-restrictions", http.MethodPut, "/api/v1/admin/users/9999/capability-restrictions", `{"capability":"danmaku","reason":"flood"}`, map[string]string{"uid": "9999"})
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"moderation.user_not_found"`) {
		t.Fatalf("expected 404 user_not_found, got %d %s", rec.Code, rec.Body.String())
	}

	// 5. Public monthly transparency report + invalid month validation
	guard.setViewer(nil, false)
	rec = doReq("GET /api/v1/governance/transparency/{month}", http.MethodGet, "/api/v1/governance/transparency/2026-06", ``, map[string]string{"month": "2026-06"})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"totalReports":42`) {
		t.Fatalf("transparency report failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doReq("GET /api/v1/governance/transparency/{month}", http.MethodGet, "/api/v1/governance/transparency/2026-13", ``, map[string]string{"month": "2026-13"})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"moderation.invalid_month"`) {
		t.Fatalf("expected 422 invalid_month, got %d %s", rec.Code, rec.Body.String())
	}

	// 6. Jury next case MUST NEVER leak SubjectAccountID in wire JSON!
	guard.setViewer(user, false)
	rec = doReq("GET /api/v1/jury/cases/next", http.MethodGet, "/api/v1/jury/cases/next", ``, nil)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "secret-author-uuid") {
		t.Fatalf("jury next case failed or leaked subjectAccountId: %d %s", rec.Code, rec.Body.String())
	}

	// 7. Community Notes create, list, rate
	rec = doReq("POST /api/v1/community-notes", http.MethodPost, "/api/v1/community-notes", `{"targetType":"video","targetRef":"v1","summary":"Verified context from primary official report.","classification":"misleading_or_missing_context","sources":["https://example.org/doc"]}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create community note failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doReq("POST /api/v1/community-notes/{noteId}/rate", http.MethodPost, "/api/v1/community-notes/cn-1/rate", `{"helpfulness":"helpful","tags":["clear"]}`, map[string]string{"noteId": "cn-1"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("rate community note failed: %d %s", rec.Code, rec.Body.String())
	}
}

type stubModerationGovernance struct {
	violation string
}

func (g stubModerationGovernance) CheckTargetAction(context.Context, string, int64, string) (string, error) {
	return g.violation, nil
}
func (g stubModerationGovernance) CheckRoleAssignment(context.Context, string, int64, []string) (string, error) {
	return "", nil
}
func (g stubModerationGovernance) IsProtectedRole(string) bool { return false }

func TestModerationGovernanceGuardrails(t *testing.T) {
	guard := &fakeGuard{}
	routes := fakeRoutes{}
	h := Handlers{
		Engine:     &stubEngine{},
		Accounts:   fakeAccounts{1: {AccountID: "admin-1", UID: 1}},
		Guard:      guard,
		Responder:  fakeResponder{},
		Governance: stubModerationGovernance{violation: "self_action_forbidden"},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	guard.setViewer(&access.Principal{AccountID: "admin-1", UID: 1}, true)

	req := httptest.NewRequest(http.MethodPut, "/api/v1/admin/users/1/capability-restrictions", strings.NewReader(`{"capability":"danmaku","reason":"test"}`))
	req.SetPathValue("uid", "1")
	rec := httptest.NewRecorder()
	routes["PUT /api/v1/admin/users/{uid}/capability-restrictions"].Handle.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"moderation.self_action_forbidden"`) {
		t.Fatalf("expected 409 moderation.self_action_forbidden, got %d %s", rec.Code, rec.Body.String())
	}

	reqCredit := httptest.NewRequest(http.MethodPost, "/api/v1/admin/users/1/credit-score/adjust", strings.NewReader(`{"delta":-10,"reason":"test"}`))
	reqCredit.SetPathValue("uid", "1")
	recCredit := httptest.NewRecorder()
	routes["POST /api/v1/admin/users/{uid}/credit-score/adjust"].Handle.ServeHTTP(recCredit, reqCredit)
	if recCredit.Code != http.StatusConflict || !strings.Contains(recCredit.Body.String(), `"moderation.self_action_forbidden"`) {
		t.Fatalf("expected 409 moderation.self_action_forbidden on credit deduct, got %d %s", recCredit.Code, recCredit.Body.String())
	}
}
