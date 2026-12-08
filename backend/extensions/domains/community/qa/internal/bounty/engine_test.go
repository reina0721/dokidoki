package bounty

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/ports"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type fixedClock struct{ t time.Time }

func (c *fixedClock) Now() time.Time { return c.t }

type memEscrow struct {
	mu       sync.Mutex
	balances map[string]int64
	escrows  map[string]ports.EscrowRecord
	idemKeys map[string]string
}

func newMemEscrow(initial map[string]int64) *memEscrow {
	bal := map[string]int64{}
	for k, v := range initial {
		bal[k] = v
	}
	return &memEscrow{
		balances: bal,
		escrows:  map[string]ports.EscrowRecord{},
		idemKeys: map[string]string{},
	}
}

func (m *memEscrow) Hold(_ context.Context, in ports.EscrowHoldInput) (ports.EscrowRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rec, ok := m.escrows[in.EscrowID]; ok {
		rec.Idempotent = true
		return rec, nil
	}
	if m.balances[in.PayerAccountID] < in.Amount {
		return ports.EscrowRecord{}, errors.New("insufficient virtual coin balance")
	}
	m.balances[in.PayerAccountID] -= in.Amount
	rec := ports.EscrowRecord{
		EscrowID:       in.EscrowID,
		PayerAccountID: in.PayerAccountID,
		Amount:         in.Amount,
		Reason:         in.Reason,
		RefKind:        in.RefKind,
		RefID:          in.RefID,
		Status:         "held",
		CreatedAt:      in.Now,
	}
	m.escrows[in.EscrowID] = rec
	return rec, nil
}

func (m *memEscrow) Settle(_ context.Context, in ports.EscrowSettleInput) (ports.EscrowRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if prevKey, ok := m.idemKeys["settle:"+in.IdempotencyKey]; ok && prevKey == in.EscrowID {
		rec := m.escrows[in.EscrowID]
		rec.Idempotent = true
		return rec, nil
	}
	rec, ok := m.escrows[in.EscrowID]
	if !ok {
		return ports.EscrowRecord{}, errors.New("coin escrow not found")
	}
	if rec.Status != "held" {
		return ports.EscrowRecord{}, errors.New("coin escrow already settled")
	}
	var sum int64
	for _, p := range in.Payouts {
		if p.Amount <= 0 {
			return ports.EscrowRecord{}, errors.New("invalid coin escrow payouts")
		}
		sum += p.Amount
	}
	if sum != rec.Amount {
		return ports.EscrowRecord{}, errors.New("invalid coin escrow payouts")
	}
	for _, p := range in.Payouts {
		m.balances[p.RecipientAccountID] += p.Amount
	}
	rec.Status = "settled"
	rec.SettledAt = in.Now
	m.escrows[in.EscrowID] = rec
	if in.IdempotencyKey != "" {
		m.idemKeys["settle:"+in.IdempotencyKey] = in.EscrowID
	}
	return rec, nil
}

func (m *memEscrow) Refund(_ context.Context, in ports.EscrowRefundInput) (ports.EscrowRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if prevKey, ok := m.idemKeys["refund:"+in.IdempotencyKey]; ok && prevKey == in.EscrowID {
		rec := m.escrows[in.EscrowID]
		rec.Idempotent = true
		return rec, nil
	}
	rec, ok := m.escrows[in.EscrowID]
	if !ok {
		return ports.EscrowRecord{}, errors.New("coin escrow not found")
	}
	if rec.Status != "held" {
		return ports.EscrowRecord{}, errors.New("coin escrow already settled")
	}
	m.balances[rec.PayerAccountID] += rec.Amount
	rec.Status = "refunded"
	rec.SettledAt = in.Now
	m.escrows[in.EscrowID] = rec
	if in.IdempotencyKey != "" {
		m.idemKeys["refund:"+in.IdempotencyKey] = in.EscrowID
	}
	return rec, nil
}

func (m *memEscrow) GetEscrow(_ context.Context, escrowID string) (ports.EscrowRecord, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.escrows[escrowID]
	return rec, ok, nil
}

type spyJobs struct {
	mu       sync.Mutex
	enqueued []jobs.Request
	canceled []string
}

func (j *spyJobs) Enqueue(_ context.Context, req jobs.Request) (string, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.enqueued = append(j.enqueued, req)
	return "job-1", nil
}

func (j *spyJobs) CancelByDedupe(_ context.Context, dedupeKey string) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.canceled = append(j.canceled, dedupeKey)
	return nil
}

func (j *spyJobs) GetStatus(_ context.Context, _ string) (jobs.Record, bool, error) {
	return jobs.Record{}, false, nil
}

type spyNotifications struct {
	mu     sync.Mutex
	events []ports.NoticeEvent
}

func (n *spyNotifications) Notify(_ context.Context, ev ports.NoticeEvent) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.events = append(n.events, ev)
	return nil
}

func (n *spyNotifications) EnqueueFanout(_ context.Context, _ ports.FanoutEvent) error { return nil }

type stubCfgReader struct {
	raw []byte
}

func (s stubCfgReader) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns == "qa" && len(s.raw) > 0 {
		return s.raw, 1, true, nil
	}
	return nil, 0, false, nil
}

type failRef struct{}

func (failRef) Attach(_ context.Context, _, _, _, _, _ string) error {
	return errors.New("asset ownership mismatch")
}
func (failRef) Mark(_ context.Context, _, _ string) error         { return nil }
func (failRef) Detach(_ context.Context, _, _, _, _ string) error { return nil }

func TestBountySagaCompensateAcceptAutoSplitAndZeroEligiblePolicies(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.qa", store.Schema())

	t0 := time.Date(2026, 12, 8, 8, 0, 0, 0, time.UTC)
	clk := &fixedClock{t: t0}
	esc := newMemEscrow(map[string]int64{"asker-1": 500})
	jb := &spyJobs{}
	nt := &spyNotifications{}

	// 1. Compensation Saga: question insert fails after escrow hold -> full refund!
	failStore := &store.QAStore{Store: ds, Clock: clk, References: failRef{}}
	failEng := Engine{Store: failStore, Escrow: esc, Jobs: jb, Notifications: nt, Clock: clk}
	_, err := failEng.CreateQuestion(ctx, api.CreateQuestionInput{
		AuthorAccountID: "asker-1",
		AuthorUID:       1001,
		Title:           "Will fail asset check",
		BodyMarkdown:    "body",
		BodyHTML:        "<p>body</p>",
		ImageKeys:       []string{"not-owned"},
		BountyCoins:     80,
	}, 24)
	if !errors.Is(err, api.ErrAssetOwnershipMismatch) {
		t.Fatalf("expected ErrAssetOwnershipMismatch, got %v", err)
	}
	if esc.balances["asker-1"] != 500 {
		t.Fatalf("expected compensated refund restoring balance 500, got %d", esc.balances["asker-1"])
	}

	// 2. Bounty hold + author accepts answer -> atomic settle + job cancel!
	st := &store.QAStore{Store: ds, Clock: clk}
	eng := Engine{Store: st, Escrow: esc, Jobs: jb, Notifications: nt, Clock: clk}

	qAccept, err := eng.CreateQuestion(ctx, api.CreateQuestionInput{
		AuthorAccountID: "asker-1",
		AuthorUID:       1001,
		Title:           "Accept flow question",
		BodyMarkdown:    "body",
		BodyHTML:        "<p>body</p>",
		BountyCoins:     100,
	}, 48)
	if err != nil {
		t.Fatalf("CreateQuestion(accept): %v", err)
	}
	if esc.balances["asker-1"] != 400 || qAccept.BountyStatus != api.BountyStatusHeld {
		t.Fatalf("expected balance 400 and held bounty, got bal=%d status=%s", esc.balances["asker-1"], qAccept.BountyStatus)
	}
	if len(jb.enqueued) != 1 || jb.enqueued[0].Kind != api.JobKindBountyExpire || jb.enqueued[0].DedupeKey != api.BountyExpireDedupeKey(qAccept.QuestionID) {
		t.Fatalf("expected delayed expiry job enqueued, got %+v", jb.enqueued)
	}

	ansWinner, err := st.CreateAnswer(ctx, api.CreateAnswerInput{
		QuestionID:      qAccept.QuestionID,
		AuthorAccountID: "solver-1",
		AuthorUID:       2001,
		BodyMarkdown:    "Verified fix",
		BodyHTML:        "<p>Verified fix</p>",
		Now:             t0.UnixMilli() + 1000,
	})
	if err != nil {
		t.Fatal(err)
	}

	resolvedQ, resolvedA, err := eng.AcceptAnswer(ctx, qAccept, ansWinner, t0.UnixMilli()+2000)
	if err != nil {
		t.Fatalf("AcceptAnswer: %v", err)
	}
	if resolvedQ.Status != api.QuestionStatusResolved || resolvedQ.BountyStatus != api.BountyStatusSettledAccepted || !resolvedA.Accepted {
		t.Fatalf("unexpected resolved state: q=%+v a=%+v", resolvedQ, resolvedA)
	}
	if esc.balances["solver-1"] != 100 {
		t.Fatalf("expected solver-1 credited 100 coins, got %d", esc.balances["solver-1"])
	}
	if len(jb.canceled) != 1 || jb.canceled[0] != api.BountyExpireDedupeKey(qAccept.QuestionID) {
		t.Fatalf("expected expiry job canceled, got %+v", jb.canceled)
	}

	// 3. Timeout proportional largest-remainder auto-split excluding self, collapsed, and non-positive answers!
	qSplit, err := eng.CreateQuestion(ctx, api.CreateQuestionInput{
		AuthorAccountID: "asker-1",
		AuthorUID:       1001,
		Title:           "Timeout split question",
		BodyMarkdown:    "body",
		BodyHTML:        "<p>body</p>",
		BountyCoins:     10,
	}, 1)
	if err != nil {
		t.Fatal(err)
	}

	// Create 3 eligible answers (netVotes=1 each, different createdAt -> [4, 3, 3]),
	// plus 1 self answer (netVotes=5, must be excluded),
	// plus 1 collapsed answer (netVotes=5, must be excluded),
	// plus 1 zero-vote answer (must be excluded).
	aFirst, err := st.CreateAnswer(ctx, api.CreateAnswerInput{QuestionID: qSplit.QuestionID, AuthorAccountID: "u-early", AuthorUID: 3001, BodyMarkdown: "early", BodyHTML: "<p>early</p>", Now: t0.UnixMilli() + 100})
	if err != nil {
		t.Fatal(err)
	}
	aSecond, err := st.CreateAnswer(ctx, api.CreateAnswerInput{QuestionID: qSplit.QuestionID, AuthorAccountID: "u-mid", AuthorUID: 3002, BodyMarkdown: "mid", BodyHTML: "<p>mid</p>", Now: t0.UnixMilli() + 200})
	if err != nil {
		t.Fatal(err)
	}
	aThird, err := st.CreateAnswer(ctx, api.CreateAnswerInput{QuestionID: qSplit.QuestionID, AuthorAccountID: "u-late", AuthorUID: 3003, BodyMarkdown: "late", BodyHTML: "<p>late</p>", Now: t0.UnixMilli() + 300})
	if err != nil {
		t.Fatal(err)
	}
	aSelf, err := st.CreateAnswer(ctx, api.CreateAnswerInput{QuestionID: qSplit.QuestionID, AuthorAccountID: "asker-1", AuthorUID: 1001, BodyMarkdown: "self", BodyHTML: "<p>self</p>", Now: t0.UnixMilli() + 50})
	if err != nil {
		t.Fatal(err)
	}
	aCollapsed, err := st.CreateAnswer(ctx, api.CreateAnswerInput{QuestionID: qSplit.QuestionID, AuthorAccountID: "u-collapsed", AuthorUID: 3004, BodyMarkdown: "bad", BodyHTML: "<p>bad</p>", Now: t0.UnixMilli() + 60})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.CreateAnswer(ctx, api.CreateAnswerInput{QuestionID: qSplit.QuestionID, AuthorAccountID: "u-zero", AuthorUID: 3005, BodyMarkdown: "zero", BodyHTML: "<p>zero</p>", Now: t0.UnixMilli() + 70})
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{aFirst.AnswerID, aSecond.AnswerID, aThird.AnswerID, aSelf.AnswerID, aCollapsed.AnswerID} {
		if _, err := st.VoteAnswer(ctx, api.VoteAnswerInput{AnswerID: id, AccountID: "voter-1", Value: 1, LowQualityMinDownvotes: 5, LowQualityDownvoteRatio: 0.65, Now: t0.UnixMilli() + 400}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.SetAnswerCollapse(ctx, api.SetAnswerCollapseInput{AnswerID: aCollapsed.AnswerID, Collapsed: true, Reason: "off_topic", ModeratorAccountID: "mod", Now: t0.UnixMilli() + 450}); err != nil {
		t.Fatal(err)
	}

	// Advance clock past bountyExpiresAt (1 hour).
	clk.t = t0.Add(2 * time.Hour)
	resSplit, err := eng.ExpireQuestionBounty(ctx, qSplit.QuestionID)
	if err != nil {
		t.Fatalf("ExpireQuestionBounty(split): %v", err)
	}
	if resSplit.Skipped || resSplit.Outcome != api.BountyStatusSettledAutoSplit || len(resSplit.Payouts) != 3 {
		t.Fatalf("unexpected auto-split result: %+v", resSplit)
	}
	if esc.balances["u-early"] != 4 || esc.balances["u-mid"] != 3 || esc.balances["u-late"] != 3 {
		t.Fatalf("expected deterministic [4,3,3] split, got early=%d mid=%d late=%d", esc.balances["u-early"], esc.balances["u-mid"], esc.balances["u-late"])
	}
	if esc.balances["u-collapsed"] != 0 || esc.balances["u-zero"] != 0 {
		t.Fatalf("excluded answers must receive 0 coins")
	}

	// Idempotent re-run is skipped with zero double-credit.
	resAgain, err := eng.ExpireQuestionBounty(ctx, qSplit.QuestionID)
	if err != nil || !resAgain.Skipped || esc.balances["u-early"] != 4 {
		t.Fatalf("expected idempotent skip on retry: res=%+v err=%v", resAgain, err)
	}

	// 4. Zero eligible answers -> default refund policy returns full bounty to asker!
	clk.t = t0
	qRefund, err := eng.CreateQuestion(ctx, api.CreateQuestionInput{
		AuthorAccountID: "asker-1",
		AuthorUID:       1001,
		Title:           "Zero eligible refund",
		BodyMarkdown:    "body",
		BodyHTML:        "<p>body</p>",
		BountyCoins:     40,
	}, 1)
	if err != nil {
		t.Fatal(err)
	}
	balAfterHold := esc.balances["asker-1"]
	clk.t = t0.Add(2 * time.Hour)
	stats, err := eng.SweepExpiredBounties(ctx)
	if err != nil {
		t.Fatalf("SweepExpiredBounties: %v", err)
	}
	if stats.Refunded != 1 || esc.balances["asker-1"] != balAfterHold+40 {
		t.Fatalf("expected refund of 40 coins, stats=%+v balBefore=%d balAfter=%d", stats, balAfterHold, esc.balances["asker-1"])
	}
	qRefundAfter, err := st.GetQuestion(ctx, qRefund.QuestionID)
	if err != nil || qRefundAfter.BountyStatus != api.BountyStatusRefunded {
		t.Fatalf("expected refunded status persisted: %+v err=%v", qRefundAfter, err)
	}

	// 5. Zero eligible answers with timeoutZeroEligiblePolicy="treasury" settles to system:treasury!
	treasuryCfg, _ := json.Marshal(map[string]any{"timeoutZeroEligiblePolicy": "treasury"})
	treasuryEng := Engine{Store: st, RuntimeCfg: stubCfgReader{raw: treasuryCfg}, Escrow: esc, Notifications: nt, Clock: clk}
	clk.t = t0
	qTreas, err := treasuryEng.CreateQuestion(ctx, api.CreateQuestionInput{
		AuthorAccountID: "asker-1",
		AuthorUID:       1001,
		Title:           "Zero eligible treasury",
		BodyMarkdown:    "body",
		BodyHTML:        "<p>body</p>",
		BountyCoins:     25,
	}, 1)
	if err != nil {
		t.Fatal(err)
	}
	clk.t = t0.Add(2 * time.Hour)
	resTreas, err := treasuryEng.ExpireQuestionBounty(ctx, qTreas.QuestionID)
	if err != nil || resTreas.Skipped || esc.balances[api.SystemTreasuryAccount] != 25 {
		t.Fatalf("expected 25 coins settled to system:treasury, res=%+v bal=%d err=%v", resTreas, esc.balances[api.SystemTreasuryAccount], err)
	}
}
