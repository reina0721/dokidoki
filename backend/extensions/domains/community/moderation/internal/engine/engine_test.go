package engine

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/internal/registry"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type fakeClock struct{ now time.Time }

func (f *fakeClock) Now() time.Time { return f.now }

type fakeReloaderChecker struct {
	mu          sync.Mutex
	reloadCount int
	rules       []contentfilter.Rule
}

func (f *fakeReloaderChecker) Reload(rules []contentfilter.Rule) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reloadCount++
	f.rules = append([]contentfilter.Rule(nil), rules...)
}

func (f *fakeReloaderChecker) Check(_ context.Context, text string) contentfilter.Decision {
	f.mu.Lock()
	rules := append([]contentfilter.Rule(nil), f.rules...)
	f.mu.Unlock()
	norm := NormalizeVariantText(text)
	highest := contentfilter.ActionAllow
	sanitized := text
	var matched, cats []string
	for _, r := range rules {
		if strings.Contains(norm, NormalizeVariantText(r.Word)) {
			if r.Action.Severity() > highest.Severity() {
				highest = r.Action
			}
			matched = append(matched, r.Word)
			if r.Category != "" {
				cats = append(cats, r.Category)
			}
			if r.Action == contentfilter.ActionMask {
				sanitized = strings.ReplaceAll(sanitized, r.Word, r.Replacement)
			}
		}
	}
	return contentfilter.Decision{
		Action:       highest,
		Sanitized:    sanitized,
		MatchedWords: matched,
		Categories:   cats,
	}
}

type fakeBroker struct {
	mu   sync.Mutex
	subs map[string][]func(context.Context, []byte)
	pubs int
}

func newFakeBroker() *fakeBroker { return &fakeBroker{subs: map[string][]func(context.Context, []byte){}} }

func (b *fakeBroker) Publish(ctx context.Context, channel string, payload []byte) error {
	b.mu.Lock()
	b.pubs++
	handlers := append([]func(context.Context, []byte){}, b.subs[channel]...)
	b.mu.Unlock()
	for _, h := range handlers {
		h(ctx, payload)
	}
	return nil
}

func (b *fakeBroker) Subscribe(_ context.Context, channel string, handler func(context.Context, []byte)) (func(), error) {
	b.mu.Lock()
	b.subs[channel] = append(b.subs[channel], handler)
	idx := len(b.subs[channel]) - 1
	b.mu.Unlock()
	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if idx < len(b.subs[channel]) {
			b.subs[channel][idx] = func(context.Context, []byte) {}
		}
	}, nil
}

type fakeAudit struct {
	mu     sync.Mutex
	events []audit.Event
}

func (a *fakeAudit) Record(_ context.Context, ev audit.Event) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, ev)
	return nil
}

type fakeInbox struct {
	mu      sync.Mutex
	notices []NoticeEvent
}

func (f *fakeInbox) Notify(_ context.Context, ev NoticeEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.notices = append(f.notices, ev)
	return nil
}

func (f *fakeInbox) EnqueueFanout(_ context.Context, _ FanoutEvent) error { return nil }

type fakeRuntimeCfg struct {
	raw []byte
}

func (f fakeRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != "moderation" || len(f.raw) == 0 {
		return nil, 0, false, nil
	}
	return f.raw, 1, true, nil
}

// Item 1: Tiered sensitive word management, live dry-run, hot-reload, and multi-replica broker reload.
func TestSensitiveWordsHotReloadAndDryRun(t *testing.T) {
	ctx := t.Context()
	st := newMemStore()
	nodeAFilter := &fakeReloaderChecker{}
	nodeBFilter := &fakeReloaderChecker{}
	broker := newFakeBroker()
	aud := &fakeAudit{}
	clk := &fakeClock{now: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)}

	nodeA := New(Options{Store: st, Reloader: nodeAFilter, Checker: nodeAFilter, Broker: broker, Audit: aud, Clock: clk})
	nodeB := New(Options{Store: st, Reloader: nodeBFilter, Checker: nodeBFilter, Broker: broker, Clock: clk})

	// Seed one word before host Init to verify startup preload into contentfilter.reloader@1.
	_, err := st.CreateSensitiveWord(ctx, api.SensitiveWordInput{
		Word: "badword", Tier: api.TierMask, Category: "profanity", Replacement: "***", Now: clk.now.UnixMilli(),
	})
	if err != nil {
		t.Fatal(err)
	}

	app, err := host.New(host.Plan{
		Units: []host.Unit{
			nodeA.Unit("domains.moderation.nodeA"),
			nodeB.Unit("domains.moderation.nodeB"),
		},
	}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = app.Stop(context.Background()) }()

	// Both replicas loaded initial rule during Unit.Init.
	if dec := nodeAFilter.Check(ctx, "hello bad-word!"); dec.Action != contentfilter.ActionMask {
		t.Fatalf("expected Init preload to match mask rule, got %+v", dec)
	}

	// Admin adds a reject-tier rule on nodeA -> instantaneous hot-reload on nodeA AND broker broadcast to nodeB!
	w, err := nodeA.AddSensitiveWord(ctx, api.SensitiveWordInput{
		Word: "forbiddenPhrase", Tier: api.TierReject, Category: "illegal", ActorID: "admin-1",
	})
	if err != nil {
		t.Fatalf("AddSensitiveWord: %v", err)
	}
	dryRun, err := nodeB.DryRunSensitiveWords(ctx, "Testing F.O.R.B.I.D.D.E.N phrase and badword!")
	if err != nil {
		t.Fatalf("DryRunSensitiveWords: %v", err)
	}
	if dryRun.EffectiveTier != api.TierReject {
		t.Fatalf("expected reject tier on nodeB via broker hot-reload, got %+v", dryRun)
	}
	if len(dryRun.MatchedWords) < 2 {
		t.Fatalf("expected both badword and forbiddenPhrase matched, got %+v", dryRun.MatchedWords)
	}

	// Update + import + delete each trigger hot-reload cleanly.
	newTier := api.TierSilentQueue
	if _, err := nodeA.UpdateSensitiveWord(ctx, w.WordID, api.SensitiveWordPatch{Tier: &newTier, ActorID: "admin-1"}); err != nil {
		t.Fatalf("UpdateSensitiveWord: %v", err)
	}
	dryRun2, _ := nodeA.DryRunSensitiveWords(ctx, "forbiddenPhrase")
	if dryRun2.EffectiveTier != api.TierSilentQueue {
		t.Fatalf("expected updated tier silent_queue, got %+v", dryRun2)
	}

	created, updated, err := nodeA.ImportSensitiveWords(ctx, []api.SensitiveWordInput{
		{Word: "spamlink", Tier: api.TierPostThenReview, Category: "spam", ActorID: "admin-1"},
		{Word: "badword", Tier: api.TierMask, Category: "profanity", Replacement: "[x]", ActorID: "admin-1"},
	})
	if err != nil || created != 1 || updated != 1 {
		t.Fatalf("ImportSensitiveWords: created=%d updated=%d err=%v", created, updated, err)
	}

	if err := nodeA.DeleteSensitiveWord(ctx, w.WordID, "admin-1"); err != nil {
		t.Fatalf("DeleteSensitiveWord: %v", err)
	}
	dryRun3, _ := nodeA.DryRunSensitiveWords(ctx, "forbiddenPhrase")
	if dryRun3.EffectiveTier != string(contentfilter.ActionAllow) {
		t.Fatalf("expected allow after delete, got %+v", dryRun3)
	}
}

// Items 2 & 3: Report snapshot freeze, dedupe merge, auto-escalation, atomic lease collision,
// adjudication (target removal + notifications + audit), batch resolve, and QA sampling accuracy.
func TestReportsMergeEscalationLeaseCollisionResolveAndQA(t *testing.T) {
	ctx := t.Context()
	st := newMemStore()
	inbox := &fakeInbox{}
	aud := &fakeAudit{}
	clk := &fakeClock{now: time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)}

	var removedIDs []string
	var restoredIDs []string
	targets := registry.NewTargets()
	if err := targets.AddModerationTarget(content.ModerationTarget{
		TargetType: "comment",
		Snapshot: func(_ context.Context, targetID string) (content.ModerationSnapshot, bool, error) {
			return content.ModerationSnapshot{
				TargetType:      "comment",
				TargetID:        targetID,
				AuthorAccountID: "author-1",
				AuthorUID:       1001,
				Title:           "Comment snapshot",
				Body:            "Frozen offensive content",
				Status:          "published",
			}, true, nil
		},
		Remove: func(_ context.Context, targetID, _, _ string) error {
			removedIDs = append(removedIDs, targetID)
			return nil
		},
		Restore: func(_ context.Context, targetID, _, _ string) error {
			restoredIDs = append(restoredIDs, targetID)
			return nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	svc := New(Options{
		Store:         st,
		Targets:       targets.Seal(),
		Notifications: inbox,
		Audit:         aud,
		RuntimeCfg:    fakeRuntimeCfg{raw: []byte(`{"escalationThreshold": 3, "caseLeaseMinutes": 15, "qaSamplingRate": 1.0}`)},
		Clock:         clk,
	})

	// Report #1 creates open case with frozen snapshot.
	r1, err := svc.SubmitReport(ctx, api.SubmitReportInput{
		ReporterAccountID: "rep-1", ReporterUID: 2001, TargetType: "comment", TargetID: "c-42", ReasonCategory: "harassment", Description: "rude",
	})
	if err != nil {
		t.Fatalf("report 1: %v", err)
	}
	if r1.Case.Snapshot.Body != "Frozen offensive content" || r1.Escalated {
		t.Fatalf("unexpected report 1 outcome: %+v", r1)
	}

	// Duplicate report from rep-1 on same open case MUST be rejected.
	if _, err := svc.SubmitReport(ctx, api.SubmitReportInput{
		ReporterAccountID: "rep-1", ReporterUID: 2001, TargetType: "comment", TargetID: "c-42", ReasonCategory: "spam",
	}); !errors.Is(err, api.ErrDuplicateReport) {
		t.Fatalf("expected ErrDuplicateReport, got %v", err)
	}

	// Report #2 merges into same case.
	r2, err := svc.SubmitReport(ctx, api.SubmitReportInput{
		ReporterAccountID: "rep-2", ReporterUID: 2002, TargetType: "comment", TargetID: "c-42", ReasonCategory: "harassment",
	})
	if err != nil || r2.Case.CaseID != r1.Case.CaseID || r2.Case.ReportCount != 2 || r2.Escalated {
		t.Fatalf("unexpected report 2 merge: %+v err=%v", r2, err)
	}

	// Report #3 hits escalationThreshold=3 -> auto-escalates priority!
	r3, err := svc.SubmitReport(ctx, api.SubmitReportInput{
		ReporterAccountID: "rep-3", ReporterUID: 2003, TargetType: "comment", TargetID: "c-42", ReasonCategory: "hate_speech",
	})
	if err != nil || !r3.Escalated || r3.Case.PriorityScore < r2.Case.PriorityScore+escalationPriorityBump {
		t.Fatalf("expected auto-escalation on report #3: prev=%d now=%+v err=%v", r2.Case.PriorityScore, r3, err)
	}

	// Atomic lease lock: reviewer-A claims -> reviewer-B gets ErrLeaseConflict!
	claimed, err := svc.ClaimCase(ctx, r1.Case.CaseID, "reviewer-A", 0)
	if err != nil || claimed.LeasedBy != "reviewer-A" || claimed.Status != api.CaseStatusInReview {
		t.Fatalf("ClaimCase reviewer-A: %+v err=%v", claimed, err)
	}
	if _, err := svc.ClaimCase(ctx, r1.Case.CaseID, "reviewer-B", 0); !errors.Is(err, api.ErrLeaseConflict) {
		t.Fatalf("expected ErrLeaseConflict for reviewer-B, got %v", err)
	}
	if _, err := svc.ResolveCase(ctx, api.ResolveCaseInput{
		CaseID: r1.Case.CaseID, ReviewerID: "reviewer-B", Decision: api.DecisionDismiss, Reason: "steal attempt",
	}); !errors.Is(err, api.ErrLeaseConflict) {
		t.Fatalf("expected ResolveCase by non-holder reviewer-B to fail with ErrLeaseConflict, got %v", err)
	}

	// After 16 minutes lease expires -> reviewer-B can take over cleanly!
	clk.now = clk.now.Add(16 * time.Minute)
	claimedB, err := svc.ClaimCase(ctx, r1.Case.CaseID, "reviewer-B", 0)
	if err != nil || claimedB.LeasedBy != "reviewer-B" {
		t.Fatalf("expected reviewer-B takeover after TTL expiry, got %+v err=%v", claimedB, err)
	}

	// Resolve with remove_content + capability restriction + credit deduction!
	resolved, err := svc.ResolveCase(ctx, api.ResolveCaseInput{
		CaseID:          r1.Case.CaseID,
		ReviewerID:      "reviewer-B",
		Decision:        api.DecisionRemoveContent,
		Reason:          "confirmed hate speech",
		ViolationClause: "Rule 3.2",
		Capability:      api.CapComment,
		DurationSeconds: 3600,
		CreditDelta:     -15,
	})
	if err != nil || resolved.Status != api.CaseStatusResolved {
		t.Fatalf("ResolveCase: %+v err=%v", resolved, err)
	}
	if len(removedIDs) != 1 || removedIDs[0] != "c-42" {
		t.Fatalf("expected ModerationTarget.Remove(c-42), got %v", removedIDs)
	}
	// Verify all 3 reporters + 1 subject were notified (4 system notices total).
	if len(inbox.notices) != 4 {
		t.Fatalf("expected 4 notifications (1 penalty + 3 report receipts), got %d", len(inbox.notices))
	}

	// Verify reporter tracking receipt.
	myReps, total, err := svc.ListMyReports(ctx, "rep-1", "", 1, 20)
	if err != nil || total != 1 || myReps[0].CaseDecision != api.DecisionRemoveContent {
		t.Fatalf("ListMyReports: %+v total=%d err=%v", myReps, total, err)
	}

	// Create a second case for bounded batch-resolve testing.
	rBatch, err := svc.SubmitReport(ctx, api.SubmitReportInput{
		ReporterAccountID: "rep-1", ReporterUID: 2001, TargetType: "comment", TargetID: "c-99", ReasonCategory: "spam",
	})
	if err != nil {
		t.Fatal(err)
	}
	batchRes, err := svc.BatchResolveCases(ctx, []string{rBatch.Case.CaseID, "nonexistent-case"}, api.ResolveCaseInput{
		ReviewerID: "reviewer-B", Decision: api.DecisionDismiss, Reason: "batch dismiss",
	})
	if err != nil || len(batchRes.Succeeded) != 1 || len(batchRes.Failed) != 1 || batchRes.Failed[0].Code != "moderation.not_found" {
		t.Fatalf("BatchResolveCases: %+v err=%v", batchRes, err)
	}

	// QA Sampling: draw (rate 1.0) -> review one accurate, one overturned -> accuracy 0.5!
	samples, err := svc.DrawQASamples(ctx, "reviewer-B", nil, 10, "qa-lead", 0)
	if err != nil || len(samples) != 2 {
		t.Fatalf("DrawQASamples: len=%d err=%v", len(samples), err)
	}
	if _, _, err := svc.ReviewQASample(ctx, samples[0].SampleID, "qa-lead", api.QAVerdictAccurate, "good", 0); err != nil {
		t.Fatal(err)
	}
	_, stats, err := svc.ReviewQASample(ctx, samples[1].SampleID, "qa-lead", api.QAVerdictOverturned, "too harsh", 0)
	if err != nil || stats.ReviewedCount != 2 || stats.AccurateCount != 1 || stats.OverturnedCount != 1 || stats.AccuracyRate != 0.5 {
		t.Fatalf("unexpected QA stats: %+v err=%v", stats, err)
	}

	// Verify appeal overturn restores credit score, lifts comment restriction, and invokes ModerationTarget.Restore!
	pens, _, err := svc.ListMyPenalties(ctx, "author-1", 1, 10)
	if err != nil || len(pens) != 1 {
		t.Fatalf("ListMyPenalties: %+v err=%v", pens, err)
	}
	appeal, err := svc.SubmitAppeal(ctx, api.SubmitAppealInput{
		PenaltyID: pens[0].PenaltyID, AccountID: "author-1", UID: 1001, Statement: "Context was satire", EvidenceAssetKeys: []string{"ev-1"},
	})
	if err != nil {
		t.Fatalf("SubmitAppeal: %v", err)
	}
	if _, err := svc.ResolveAppeal(ctx, api.ResolveAppealInput{
		AppealID: appeal.AppealID, ReviewerID: "appeal-admin", Decision: "approve", ResolutionNote: "overturned on appeal",
	}); err != nil {
		t.Fatalf("ResolveAppeal approve: %v", err)
	}
	// Credit score restored back to 100!
	cs, err := svc.GetCreditScoreStatus(ctx, "author-1", 1001, 0)
	if err != nil || cs.Score != 100 {
		t.Fatalf("expected credit score restored to 100, got %+v err=%v", cs, err)
	}
	// Comment restriction lifted!
	allowed, _, _, err := svc.CheckCapability(ctx, "author-1", api.CapComment, 0)
	if err != nil || !allowed {
		t.Fatalf("expected comment capability restored after appeal approve, got allowed=%v err=%v", allowed, err)
	}
	// Content target Restore callback invoked!
	if len(restoredIDs) != 1 || restoredIDs[0] != "c-42" {
		t.Fatalf("expected ModerationTarget.Restore(c-42), got %v", restoredIDs)
	}

	// Monthly transparency report aggregates counts cleanly with zero PII.
	transp, err := svc.GetMonthlyTransparency(ctx, "2026-06")
	if err != nil {
		t.Fatalf("GetMonthlyTransparency: %v", err)
	}
	if transp.TotalReports != 4 || transp.ResolvedCases != 1 || transp.DismissedCases != 1 || transp.AppealsApproved != 1 || transp.AppealOverturnRate != 1.0 {
		t.Fatalf("unexpected monthly transparency report: %+v", transp)
	}
}

// Items 4 & 5: Fine-grained capability guard, recommend_demote, credit score bounds & clean recovery.
func TestCapabilityGuardAndCreditScoreBoundsRecovery(t *testing.T) {
	ctx := t.Context()
	st := newMemStore()
	clk := &fakeClock{now: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)}
	svc := New(Options{Store: st, Clock: clk})
	guardFn := EvaluateCapabilityGuard(st, clk)

	// Restrict danmaku for 60s and recommend_demote permanently.
	if _, _, err := svc.SetCapabilityRestriction(ctx, api.SetCapabilityRestrictionInput{
		AccountID: "u-cap", UID: 5001, Capability: api.CapDanmaku, Reason: "danmaku flood", DurationSeconds: 60, IssuedBy: "mod-1",
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.SetCapabilityRestriction(ctx, api.SetCapabilityRestrictionInput{
		AccountID: "u-cap", UID: 5001, Capability: api.CapRecommendDemote, Reason: "clickbait", DurationSeconds: 0, IssuedBy: "mod-1",
	}); err != nil {
		t.Fatal(err)
	}

	// CapabilityGuard denies danmaku, allows comment, and IsDemoted returns true.
	decDanmaku, err := guardFn(ctx, "u-cap", api.CapDanmaku)
	if err != nil || decDanmaku.Allowed || decDanmaku.Reason != "danmaku flood" {
		t.Fatalf("expected danmaku denied, got %+v err=%v", decDanmaku, err)
	}
	decComment, err := guardFn(ctx, "u-cap", api.CapComment)
	if err != nil || !decComment.Allowed {
		t.Fatalf("expected comment allowed while only danmaku restricted, got %+v err=%v", decComment, err)
	}
	demoted, err := st.IsDemoted(ctx, "u-cap")
	if err != nil || !demoted {
		t.Fatalf("expected IsDemoted=true, got %v err=%v", demoted, err)
	}

	// Advance 61s -> timed danmaku restriction expires automatically while permanent demotion persists.
	clk.now = clk.now.Add(61 * time.Second)
	decExpired, err := guardFn(ctx, "u-cap", api.CapDanmaku)
	if err != nil || !decExpired.Allowed {
		t.Fatalf("expected timed danmaku restriction to expire, got %+v err=%v", decExpired, err)
	}
	if err := svc.RevokeCapabilityRestriction(ctx, "u-cap", api.CapRecommendDemote, "mod-1", 0); err != nil {
		t.Fatal(err)
	}
	demotedAfter, _ := st.IsDemoted(ctx, "u-cap")
	if demotedAfter {
		t.Fatal("expected IsDemoted=false after revoke")
	}

	// Credit score bounds clamping [0, 100] & periodic clean recovery after 30 days.
	csMin, _, _, err := svc.AdjustCreditScore(ctx, api.AdjustCreditInput{
		AccountID: "u-score", UID: 5002, Delta: -150, Reason: "severe violation", ActorAccountID: "mod-1",
	})
	if err != nil || csMin.Score != 0 {
		t.Fatalf("expected credit score clamped at floor 0, got %+v err=%v", csMin, err)
	}

	// Advance 60 days cleanly -> recovers 2 windows * 5 points = 10 points!
	clk.now = clk.now.Add(60 * 24 * time.Hour)
	stRec, err := svc.GetCreditScoreStatus(ctx, "u-score", 5002, 0)
	if err != nil || stRec.Score != 10 {
		t.Fatalf("expected 10 points clean recovery after 60 days, got %+v err=%v", stRec, err)
	}

	// Adding +200 clamps at ceiling 100.
	csMax, _, _, err := svc.AdjustCreditScore(ctx, api.AdjustCreditInput{
		AccountID: "u-score", UID: 5002, Delta: 200, Reason: "manual restore", ActorAccountID: "mod-1",
	})
	if err != nil || csMax.Score != 100 {
		t.Fatalf("expected credit score clamped at ceiling 100, got %+v err=%v", csMax, err)
	}
}

// Item 6: Crowdsourced Discipline Jury eligibility, anonymization scrubbing, self-judge prevention & quorum settlement.
func TestDisciplineJuryAnonymizationAndQuorumConsensus(t *testing.T) {
	ctx := t.Context()
	st := newMemStore()
	clk := &fakeClock{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}

	var removed []string
	targets := registry.NewTargets()
	_ = targets.AddModerationTarget(content.ModerationTarget{
		TargetType: "danmaku",
		Snapshot: func(_ context.Context, targetID string) (content.ModerationSnapshot, bool, error) {
			return content.ModerationSnapshot{
				TargetType:      "danmaku",
				TargetID:        targetID,
				AuthorAccountID: "offender-99",
				AuthorUID:       998877,
				Title:           "Disputed danmaku by @offender_name",
				Body:            "Contact me at bad@example.com or uid:998877 https://site.test/space/998877 offender-99",
			}, true, nil
		},
		Remove: func(_ context.Context, targetID, _, _ string) error {
			removed = append(removed, targetID)
			return nil
		},
	})

	svc := New(Options{
		Store:      st,
		Targets:    targets.Seal(),
		RuntimeCfg: fakeRuntimeCfg{raw: []byte(`{"juryMinCreditScore": 90, "juryQuorum": 9, "juryConsensusRatio": 0.67}`)},
		Clock:      clk,
	})

	// Low-credit user CANNOT join jury.
	_, _, _, _ = svc.AdjustCreditScore(ctx, api.AdjustCreditInput{
		AccountID: "low-credit", UID: 10, Delta: -20, Reason: "prior warning", ActorAccountID: "mod-1",
	})
	if _, err := svc.ApplyJury(ctx, "low-credit", 10, 0); !errors.Is(err, api.ErrJuryIneligible) {
		t.Fatalf("expected ErrJuryIneligible for score=80, got %v", err)
	}

	// Report creates source case, admin escalates to jury -> payload MUST be scrubbed!
	rep, err := svc.SubmitReport(ctx, api.SubmitReportInput{
		ReporterAccountID: "reporter-1", ReporterUID: 101, TargetType: "danmaku", TargetID: "dm-77", ReasonCategory: "harassment",
	})
	if err != nil {
		t.Fatal(err)
	}
	jcase, err := svc.CreateJuryCase(ctx, api.CreateJuryCaseInput{
		SourceCaseID: rep.Case.CaseID, ActorID: "admin-1",
	})
	if err != nil {
		t.Fatalf("CreateJuryCase: %v", err)
	}
	for _, leaked := range []string{"offender-99", "998877", "bad@example.com", "@offender_name", "https://site.test/space/998877"} {
		if strings.Contains(jcase.ScrubbedBody, leaked) || strings.Contains(jcase.ScrubbedTitle, leaked) {
			t.Fatalf("jury payload leaked PII/identifier %q: title=%q body=%q", leaked, jcase.ScrubbedTitle, jcase.ScrubbedBody)
		}
	}

	// Enroll author (score 100) and verify self-judging is blocked on NextJuryCase & VoteJuryCase!
	if _, err := svc.ApplyJury(ctx, "offender-99", 998877, 0); err != nil {
		t.Fatal(err)
	}
	if next, err := svc.NextJuryCase(ctx, "offender-99", 998877, 0); err != nil || next != nil {
		t.Fatalf("author must NOT receive own jury case, got %+v err=%v", next, err)
	}
	if _, err := svc.VoteJuryCase(ctx, api.CastJuryVoteInput{
		JuryCaseID: jcase.JuryCaseID, JurorAccountID: "offender-99", JurorUID: 998877, Verdict: api.JuryVerdictNoViolation,
	}); !errors.Is(err, api.ErrJurySelfJudge) {
		t.Fatalf("expected ErrJurySelfJudge, got %v", err)
	}

	// Enroll 9 independent jurors: 7 vote violation, 2 vote no_violation -> 7/9 = 0.777 >= 0.67 -> auto-settles on 9th vote!
	for i := 1; i <= 9; i++ {
		jid := "juror-" + string(rune('0'+i))
		if _, err := svc.ApplyJury(ctx, jid, int64(3000+i), 0); err != nil {
			t.Fatalf("ApplyJury %s: %v", jid, err)
		}
		verdict := api.JuryVerdictViolation
		if i > 7 {
			verdict = api.JuryVerdictNoViolation
		}
		out, err := svc.VoteJuryCase(ctx, api.CastJuryVoteInput{
			JuryCaseID: jcase.JuryCaseID, JurorAccountID: jid, JurorUID: int64(3000 + i), Verdict: verdict, ReasonTag: "rule_check",
		})
		if err != nil {
			t.Fatalf("vote %d: %v", i, err)
		}
		if i == 1 {
			// Duplicate vote rejected.
			if _, dupErr := svc.VoteJuryCase(ctx, api.CastJuryVoteInput{
				JuryCaseID: jcase.JuryCaseID, JurorAccountID: jid, JurorUID: int64(3000 + i), Verdict: verdict,
			}); !errors.Is(dupErr, api.ErrAlreadyVoted) {
				t.Fatalf("expected ErrAlreadyVoted, got %v", dupErr)
			}
		}
		if i < 9 && out.Settled {
			t.Fatalf("case must not settle before quorum=9 (settled at %d)", i)
		}
		if i == 9 {
			if !out.Settled || out.Case.FinalVerdict != api.JuryVerdictViolation {
				t.Fatalf("expected violation consensus at vote 9, got %+v", out)
			}
		}
	}
	if len(removed) != 1 || removed[0] != "dm-77" {
		t.Fatalf("expected jury violation consensus to invoke ModerationTarget.Remove(dm-77), got %v", removed)
	}
}

// Item 7: Community Notes creation, URL validation, and bridging consensus end-to-end.
func TestCommunityNotesBridgingConsensusEndToEnd(t *testing.T) {
	ctx := t.Context()
	st := newMemStore()
	clk := &fakeClock{now: time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)}
	svc := New(Options{Store: st, Clock: clk})

	// Invalid source URL rejected.
	if _, err := svc.CreateCommunityNote(ctx, api.CreateCommunityNoteInput{
		TargetType: "video", TargetRef: "v-1", AuthorAccountID: "author-n",
		Summary:        "This video omits critical publication date context.",
		Classification: api.NoteClassMisleading,
		Sources:        []string{"javascript:alert(1)"},
	}); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("expected invalid source URL rejection, got %v", err)
	}

	// Seed two polarized history notes so raters a1..a6 form Group A and b1..b4 form Group B.
	h1, err := svc.CreateCommunityNote(ctx, api.CreateCommunityNoteInput{
		TargetType: "video", TargetRef: "v-hist-1", AuthorAccountID: "seed-1",
		Summary: "Historical polarized context note one for calibration.", Classification: api.NoteClassMisleading,
		Sources: []string{"https://example.org/ref1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	h2, err := svc.CreateCommunityNote(ctx, api.CreateCommunityNoteInput{
		TargetType: "video", TargetRef: "v-hist-2", AuthorAccountID: "seed-2",
		Summary: "Historical polarized context note two for calibration.", Classification: api.NoteClassNotMisleading,
		Sources: []string{"https://example.org/ref2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	groupA := []string{"a1", "a2", "a3", "a4", "a5", "a6"}
	groupB := []string{"b1", "b2", "b3", "b4"}
	for _, u := range groupA {
		_, _ = svc.RateCommunityNote(ctx, api.RateCommunityNoteInput{NoteID: h1.NoteID, RaterAccountID: u, Helpfulness: api.RatingHelpful})
		_, _ = svc.RateCommunityNote(ctx, api.RateCommunityNoteInput{NoteID: h2.NoteID, RaterAccountID: u, Helpfulness: api.RatingNotHelpful})
	}
	for _, u := range groupB {
		_, _ = svc.RateCommunityNote(ctx, api.RateCommunityNoteInput{NoteID: h1.NoteID, RaterAccountID: u, Helpfulness: api.RatingNotHelpful})
		_, _ = svc.RateCommunityNote(ctx, api.RateCommunityNoteInput{NoteID: h2.NoteID, RaterAccountID: u, Helpfulness: api.RatingHelpful})
	}

	// 1. Partisan note brigaded ONLY by Group A (6 helpful from Group A, 1 not_helpful from Group B) -> NOT published!
	partisan, err := svc.CreateCommunityNote(ctx, api.CreateCommunityNoteInput{
		TargetType: "video", TargetRef: "v-target", AuthorAccountID: "author-partisan",
		Summary: "Partisan claim supported only by one viewpoint cluster.", Classification: api.NoteClassMisleading,
		Sources: []string{"https://example.org/partisan"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range groupA {
		if _, err := svc.RateCommunityNote(ctx, api.RateCommunityNoteInput{NoteID: partisan.NoteID, RaterAccountID: u, Helpfulness: api.RatingHelpful}); err != nil {
			t.Fatal(err)
		}
	}
	pRes, err := svc.RateCommunityNote(ctx, api.RateCommunityNoteInput{NoteID: partisan.NoteID, RaterAccountID: "b1", Helpfulness: api.RatingNotHelpful})
	if err != nil {
		t.Fatal(err)
	}
	if pRes.Note.Status == api.NoteStatusHelpful {
		t.Fatalf("partisan single-cluster note must NOT become helpful: %+v", pRes.Note)
	}

	// 2. Bridging note rated helpful by 3 from Group A AND 3 from Group B -> published as helpful!
	bridging, err := svc.CreateCommunityNote(ctx, api.CreateCommunityNoteInput{
		TargetType: "video", TargetRef: "v-target", AuthorAccountID: "author-bridge",
		Summary: "Neutral verified context citing primary documentation.", Classification: api.NoteClassMisleading,
		Sources: []string{"https://example.org/primary-source"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"a1", "a2", "a3", "b1", "b2", "b3"} {
		res, err := svc.RateCommunityNote(ctx, api.RateCommunityNoteInput{NoteID: bridging.NoteID, RaterAccountID: u, Helpfulness: api.RatingHelpful})
		if err != nil {
			t.Fatal(err)
		}
		if u == "b3" && res.Note.Status != api.NoteStatusHelpful {
			t.Fatalf("expected bridging consensus to publish note, got %+v", res.Note)
		}
	}

	// Public listing without includePending shows ONLY the published bridging note, hiding the partisan note!
	pubNotes, err := svc.ListCommunityNotes(ctx, "video", "v-target", false)
	if err != nil || len(pubNotes) != 1 || pubNotes[0].NoteID != bridging.NoteID {
		t.Fatalf("expected only published bridging note in public list, got %+v err=%v", pubNotes, err)
	}
	allNotes, err := svc.ListCommunityNotes(ctx, "video", "v-target", true)
	if err != nil || len(allNotes) != 2 {
		t.Fatalf("expected 2 notes when includePending=true, got %+v err=%v", allNotes, err)
	}
}
