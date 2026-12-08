package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/eventbus"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/internal/token"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type capturedEvent struct {
	Event eventbus.Event
	InTx  bool
}

type captureEvents struct {
	mu      sync.Mutex
	items   []capturedEvent
	failOn  string
	failErr error
}

func (c *captureEvents) Publish(ctx context.Context, ev eventbus.Event) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failOn != "" && ev.Topic == c.failOn {
		return c.failErr
	}
	c.items = append(c.items, capturedEvent{
		Event: ev,
		InTx:  transaction.OwnerFrom(ctx) != "",
	})
	return nil
}

func (c *captureEvents) count(topic string) (total int, allInTx bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	allInTx = true
	for _, it := range c.items {
		if it.Event.Topic == topic {
			total++
			if !it.InTx {
				allInTx = false
			}
		}
	}
	return total, allInTx
}

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

type stubRuntimeCfg struct {
	mu  sync.Mutex
	raw []byte
}

func (r *stubRuntimeCfg) SetJSON(s string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.raw = []byte(s)
}

func (r *stubRuntimeCfg) GetRaw(_ context.Context, _ string) ([]byte, int64, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.raw) == 0 {
		return nil, 0, false, nil
	}
	return append([]byte(nil), r.raw...), 1, true, nil
}

type memCacheNS struct {
	mu   sync.Mutex
	data map[string]any
}

func (m *memCacheNS) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	if v, ok := m.Get(ctx, key); ok {
		return v, nil
	}
	ent, err := load(ctx)
	if err != nil {
		return nil, err
	}
	m.Set(ctx, key, ent)
	return ent.Value, nil
}

func (m *memCacheNS) Get(_ context.Context, key string) (any, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.data[key]
	return v, ok
}

func (m *memCacheNS) Set(_ context.Context, key string, entry hotcache.Entry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[key] = entry.Value
}

func (m *memCacheNS) Delete(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, key)
}

func (m *memCacheNS) Purge() {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.data)
}

type memCacheFactory struct {
	mu         sync.Mutex
	namespaces map[string]*memCacheNS
}

func newMemCacheFactory() *memCacheFactory {
	return &memCacheFactory{namespaces: map[string]*memCacheNS{}}
}

func (f *memCacheFactory) Namespace(spec hotcache.Spec) (hotcache.Namespace, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ns := &memCacheNS{data: map[string]any{}}
	f.namespaces[spec.Name] = ns
	return ns, nil
}

type fakeEscrowRecord struct {
	escrowID       string
	payer          string
	currency       string
	frozenCents    int64
	releasedCents  int64
	refundedCents  int64
	lastWorkKind   string
	lastWorkID     string
	lastCommBps    int
}

type fakeSettlement struct {
	mu            sync.Mutex
	balances      map[string]int64
	escrows       map[string]*fakeEscrowRecord
	idempotency   map[string]api.SettlementResult
	releaseCalls  []api.EscrowReleaseInput
	refundCalls   []api.EscrowRefundInput
	freezeCalls   []api.EscrowFreezeInput
	failNextRef   bool
}

func newFakeSettlement() *fakeSettlement {
	return &fakeSettlement{
		balances:    map[string]int64{},
		escrows:     map[string]*fakeEscrowRecord{},
		idempotency: map[string]api.SettlementResult{},
	}
}

func (s *fakeSettlement) balKey(acct, cur string) string { return acct + ":" + cur }

func (s *fakeSettlement) CreditWallet(acct, cur string, cents int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.balances[s.balKey(acct, cur)] += cents
}

func (s *fakeSettlement) Balance(acct, cur string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.balances[s.balKey(acct, cur)]
}

func (s *fakeSettlement) ChargeBuyer(_ context.Context, _ api.ChargeBuyerInput) (api.SettlementResult, error) {
	return api.SettlementResult{}, nil
}

func (s *fakeSettlement) FreezeEscrow(_ context.Context, in api.EscrowFreezeInput) (api.SettlementResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if prev, ok := s.idempotency[in.IdempotencyKey]; ok {
		prev.Idempotent = true
		return prev, nil
	}
	s.freezeCalls = append(s.freezeCalls, in)
	k := s.balKey(in.PayerAccountID, in.Currency)
	if s.balances[k] < in.AmountCents {
		return api.SettlementResult{}, errors.New("monetization: insufficient wallet balance")
	}
	s.balances[k] -= in.AmountCents
	s.escrows[in.EscrowID] = &fakeEscrowRecord{
		escrowID:    in.EscrowID,
		payer:       in.PayerAccountID,
		currency:    in.Currency,
		frozenCents: in.AmountCents,
	}
	res := api.SettlementResult{
		TxID:              "tx-freeze-" + in.EscrowID,
		OrderID:           in.RefID,
		Status:            "frozen",
		GrossCents:        in.AmountCents,
		NetCents:          in.AmountCents,
		Currency:          in.Currency,
		BuyerBalanceAfter: s.balances[k],
	}
	s.idempotency[in.IdempotencyKey] = res
	return res, nil
}

func (s *fakeSettlement) ReleaseEscrow(_ context.Context, in api.EscrowReleaseInput) (api.SettlementResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if prev, ok := s.idempotency[in.IdempotencyKey]; ok {
		prev.Idempotent = true
		return prev, nil
	}
	s.releaseCalls = append(s.releaseCalls, in)
	rec, ok := s.escrows[in.EscrowID]
	if !ok {
		return api.SettlementResult{}, errors.New("escrow not found")
	}
	fee := (in.AmountCents * int64(in.CommissionBps)) / 10000
	net := in.AmountCents - fee
	rec.releasedCents += in.AmountCents
	rec.lastWorkKind = in.WorkKind
	rec.lastWorkID = in.WorkID
	rec.lastCommBps = in.CommissionBps
	s.balances[s.balKey(in.RecipientAccountID, rec.currency)] += net
	res := api.SettlementResult{
		TxID:             "tx-release-" + in.EscrowID,
		OrderID:          in.EscrowID,
		Status:           "released",
		GrossCents:       in.AmountCents,
		PlatformFeeCents: fee,
		NetCents:         net,
		Currency:         rec.currency,
		SplitApplied:     in.WorkKind != "" && in.WorkID != "",
	}
	s.idempotency[in.IdempotencyKey] = res
	return res, nil
}

func (s *fakeSettlement) RefundEscrow(_ context.Context, in api.EscrowRefundInput) (api.SettlementResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failNextRef {
		s.failNextRef = false
		return api.SettlementResult{}, errors.New("transient settlement outage")
	}
	if prev, ok := s.idempotency[in.IdempotencyKey]; ok {
		prev.Idempotent = true
		return prev, nil
	}
	s.refundCalls = append(s.refundCalls, in)
	rec, ok := s.escrows[in.EscrowID]
	if !ok {
		return api.SettlementResult{}, errors.New("escrow not found")
	}
	rec.refundedCents += in.AmountCents
	s.balances[s.balKey(rec.payer, rec.currency)] += in.AmountCents
	res := api.SettlementResult{
		TxID:              "tx-refund-" + in.EscrowID,
		OrderID:           in.EscrowID,
		Status:            "refunded",
		GrossCents:        in.AmountCents,
		NetCents:          in.AmountCents,
		Currency:          rec.currency,
		BuyerBalanceAfter: s.balances[s.balKey(rec.payer, rec.currency)],
	}
	s.idempotency[in.IdempotencyKey] = res
	return res, nil
}

func (s *fakeSettlement) GetWalletBalance(_ context.Context, accountID, currency string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.balances[s.balKey(accountID, currency)], nil
}

type spyAssetRefs struct {
	mu       sync.Mutex
	attached []string
}

func (s *spyAssetRefs) Attach(_ context.Context, owner, purpose, entity, slot, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attached = append(s.attached, fmt.Sprintf("%s|%s|%s|%s|%s", owner, purpose, entity, slot, name))
	return nil
}
func (s *spyAssetRefs) Mark(context.Context, string, string) error           { return nil }
func (s *spyAssetRefs) Detach(context.Context, string, string, string, string) error { return nil }

type spyNotifications struct {
	mu     sync.Mutex
	events []NoticeEvent
}

func (n *spyNotifications) Notify(_ context.Context, ev NoticeEvent) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.events = append(n.events, ev)
	return nil
}
func (n *spyNotifications) EnqueueFanout(context.Context, FanoutEvent) error { return nil }

func newTestEnv(t *testing.T) (context.Context, datastore.Store, *PromotionStore, *fakeSettlement, *fakeClock, *stubRuntimeCfg, *spyAssetRefs, *spyNotifications) {
	t.Helper()
	ds := datastoretest.NewStore(t, "domains.promotions", Schema())
	clk := &fakeClock{now: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)}
	cfg := &stubRuntimeCfg{}
	settle := newFakeSettlement()
	refs := &spyAssetRefs{}
	notifs := &spyNotifications{}
	cache := newMemCacheFactory()
	st, err := New(ds, Dependencies{
		Settlement:    settle,
		AssetRefs:     refs,
		Notifications: notifs,
		RuntimeCfg:    cfg,
		HotCache:      cache,
		Clock:         clk,
	})
	if err != nil {
		t.Fatalf("New PromotionStore failed: %v", err)
	}
	return t.Context(), ds, st, settle, clk, cfg, refs, notifs
}

func TestBrandDealFullLifecycleDisclosureLockDisputeAndAutoAccept(t *testing.T) {
	ctx, db, st, settle, clk, _, _, notifs := newTestEnv(t)
	now := clk.Now().UnixMilli()

	// 1. Brand publishes brief (empty disclosureLabel defaults to localized "含商业推广").
	brief, err := st.CreateBrief(ctx, api.CreateBriefInput{
		BrandAccountID:          "brand-1",
		BrandUID:                1001,
		BrandName:               "Sakura Audio",
		Title:                   "Wireless Headphone Launch Review",
		Description:             "Produce a 5-minute hands-on video review.",
		BudgetMinCents:          20000,
		BudgetMaxCents:          80000,
		Currency:                "cny",
		TargetKinds:             []string{"video", "article"},
		TargetPartitions:        []string{"tech", "music"},
		DeliverableRequirements: "Include 60s unboxing segment.",
		Now:                     now,
	})
	if err != nil {
		t.Fatalf("CreateBrief failed: %v", err)
	}
	if brief.Currency != "CNY" || brief.Status != api.BriefStatusOpen || brief.DisclosureLabel != "含商业推广" {
		t.Fatalf("unexpected brief: %+v", brief)
	}

	// Self-quote must be rejected.
	if _, err := st.SubmitQuote(ctx, api.SubmitQuoteInput{
		BriefID:          brief.BriefID,
		CreatorAccountID: "brand-1",
		CreatorUID:       1001,
		QuotedCents:      50000,
		Now:              now,
	}); !errors.Is(err, api.ErrSelfQuoteNotAllowed) {
		t.Fatalf("expected ErrSelfQuoteNotAllowed, got %v", err)
	}

	// 2. Creator submits quote.
	deal, err := st.SubmitQuote(ctx, api.SubmitQuoteInput{
		BriefID:          brief.BriefID,
		CreatorAccountID: "creator-1",
		CreatorUID:       2001,
		QuotedCents:      50000,
		ProposalNote:     "Will deliver 4K video within 5 days.",
		Now:              now + 1000,
	})
	if err != nil || deal.Status != api.DealStatusQuoted {
		t.Fatalf("SubmitQuote failed: deal=%+v err=%v", deal, err)
	}

	// Funding with insufficient balance must fail cleanly and leave deal re-fundable.
	if _, err := st.FundDeal(ctx, deal.DealID, "brand-1", now+2000); !errors.Is(err, api.ErrInsufficientBalance) {
		t.Fatalf("expected ErrInsufficientBalance, got %v", err)
	}

	// Credit brand wallet and fund escrow.
	settle.CreditWallet("brand-1", "CNY", 200000)
	funded, err := st.FundDeal(ctx, deal.DealID, "brand-1", now+3000)
	if err != nil || funded.Deal.Status != api.DealStatusEscrowFunded || funded.Deal.EscrowID == "" {
		t.Fatalf("FundDeal failed: %+v err=%v", funded, err)
	}
	if got := settle.Balance("brand-1", "CNY"); got != 150000 {
		t.Fatalf("expected brand balance 150000 after 50000 freeze, got %d", got)
	}

	// Prime negative cache for video:vid-100 BEFORE deliverable submission to verify cache invalidation!
	beforeDisc, err := st.BatchWorkDisclosures(ctx, []string{"video:vid-100"})
	if err != nil || len(beforeDisc) != 0 {
		t.Fatalf("expected empty pre-submission disclosure, got %+v err=%v", beforeDisc, err)
	}

	// 3. Creator submits deliverable -> writes locked disclosure & invalidates hotcache.
	sub, err := st.SubmitDeliverable(ctx, api.SubmitDeliverableInput{
		DealID:           deal.DealID,
		CreatorAccountID: "creator-1",
		WorkKind:         "video",
		WorkID:           "vid-100",
		Now:              now + 4000,
	})
	if err != nil || sub.Deal.Status != api.DealStatusSubmitted || !sub.Deal.DisclosureLocked || sub.WorkKey != "video:vid-100" {
		t.Fatalf("SubmitDeliverable failed: %+v err=%v", sub, err)
	}
	wantAutoAccept := (now + 4000) + 7*millisPerDay
	if sub.Deal.AutoAcceptAt != wantAutoAccept {
		t.Fatalf("autoAcceptAt=%d, want %d", sub.Deal.AutoAcceptAt, wantAutoAccept)
	}

	// Immediately query promotions.disclosures@1.BatchWorkDisclosures -> MUST surface "含商业推广", locked=true!
	afterDisc, err := st.BatchWorkDisclosures(ctx, []string{"video:vid-100", "article:organic-1"})
	if err != nil {
		t.Fatalf("BatchWorkDisclosures failed: %v", err)
	}
	wd, ok := afterDisc["video:vid-100"]
	if !ok || !wd.ContainsCommercialPromotion || !wd.Locked || wd.DisclosureLabel != "含商业推广" || wd.BrandDealID != deal.DealID || wd.BrandName != "Sakura Audio" {
		t.Fatalf("unexpected locked work disclosure: %+v ok=%v", wd, ok)
	}
	if _, exists := afterDisc["article:organic-1"]; exists {
		t.Fatalf("organic work should not have commercial disclosure")
	}

	// Post-submission cancel must be rejected.
	if _, err := st.CancelDeal(ctx, deal.DealID, "brand-1", now+5000); !errors.Is(err, api.ErrInvalidDealState) {
		t.Fatalf("expected ErrInvalidDealState cancelling submitted deal, got %v", err)
	}

	// 4. Brand accepts deliverable -> ReleaseEscrow receives WorkKind/WorkID & 1000 bps (10%) fee!
	acc, err := st.AcceptDeliverable(ctx, deal.DealID, "brand-1", now+6000)
	if err != nil || acc.Deal.Status != api.DealStatusAcceptedSettled {
		t.Fatalf("AcceptDeliverable failed: %+v err=%v", acc, err)
	}
	if acc.Settlement.PlatformFeeCents != 5000 || acc.Settlement.NetCents != 45000 || !acc.Settlement.SplitApplied {
		t.Fatalf("unexpected settlement release outcome: %+v", acc.Settlement)
	}
	if got := settle.Balance("creator-1", "CNY"); got != 45000 {
		t.Fatalf("expected creator wallet 45000, got %d", got)
	}

	// Duplicate work binding on another deal must be rejected with ErrWorkAlreadyDisclosed!
	deal2, err := st.SubmitQuote(ctx, api.SubmitQuoteInput{
		BriefID:          brief.BriefID,
		CreatorAccountID: "creator-2",
		CreatorUID:       2002,
		QuotedCents:      30000,
		Now:              now + 7000,
	})
	if err != nil {
		t.Fatalf("SubmitQuote deal2 failed: %v", err)
	}
	if _, err := st.FundDeal(ctx, deal2.DealID, "brand-1", now+8000); err != nil {
		t.Fatalf("FundDeal deal2 failed: %v", err)
	}
	if _, err := st.SubmitDeliverable(ctx, api.SubmitDeliverableInput{
		DealID:           deal2.DealID,
		CreatorAccountID: "creator-2",
		WorkKind:         "video",
		WorkID:           "vid-100",
		Now:              now + 9000,
	}); !errors.Is(err, api.ErrWorkAlreadyDisclosed) {
		t.Fatalf("expected ErrWorkAlreadyDisclosed for duplicate work key, got %v", err)
	}

	// Pre-submission cancel on deal2 -> refunds full 30000 to brand!
	canceled, err := st.CancelDeal(ctx, deal2.DealID, "brand-1", now+10000)
	if err != nil || canceled.Deal.Status != api.DealStatusRefunded {
		t.Fatalf("CancelDeal deal2 failed: %+v err=%v", canceled, err)
	}
	if got := settle.Balance("brand-1", "CNY"); got != 150000 {
		t.Fatalf("expected brand balance restored to 150000 after refund, got %d", got)
	}

	// 5. Dispute + Admin Refund resolution.
	deal3, err := st.SubmitQuote(ctx, api.SubmitQuoteInput{
		BriefID:          brief.BriefID,
		CreatorAccountID: "creator-3",
		CreatorUID:       2003,
		QuotedCents:      40000,
		Now:              now + 11000,
	})
	if err != nil {
		t.Fatalf("SubmitQuote deal3 failed: %v", err)
	}
	if _, err := st.FundDeal(ctx, deal3.DealID, "brand-1", now+12000); err != nil {
		t.Fatalf("FundDeal deal3 failed: %v", err)
	}
	if _, err := st.SubmitDeliverable(ctx, api.SubmitDeliverableInput{
		DealID:           deal3.DealID,
		CreatorAccountID: "creator-3",
		WorkKind:         "article",
		WorkID:           "art-300",
		Now:              now + 13000,
	}); err != nil {
		t.Fatalf("SubmitDeliverable deal3 failed: %v", err)
	}
	disputed, err := st.DisputeDeal(ctx, deal3.DealID, "brand-1", "Missing required disclosure segment", now+14000)
	if err != nil || disputed.Status != api.DealStatusDisputed {
		t.Fatalf("DisputeDeal failed: %+v err=%v", disputed, err)
	}

	// 6. Deal 4 for overdue auto-accept sweep (while deal3 is disputed and must NOT be auto-accepted).
	deal4, err := st.SubmitQuote(ctx, api.SubmitQuoteInput{
		BriefID:          brief.BriefID,
		CreatorAccountID: "creator-4",
		CreatorUID:       2004,
		QuotedCents:      25000,
		Now:              now + 15000,
	})
	if err != nil {
		t.Fatalf("SubmitQuote deal4 failed: %v", err)
	}
	if _, err := st.FundDeal(ctx, deal4.DealID, "brand-1", now+16000); err != nil {
		t.Fatalf("FundDeal deal4 failed: %v", err)
	}
	if _, err := st.SubmitDeliverable(ctx, api.SubmitDeliverableInput{
		DealID:           deal4.DealID,
		CreatorAccountID: "creator-4",
		WorkKind:         "moment",
		WorkID:           "mom-400",
		Now:              now + 17000,
	}); err != nil {
		t.Fatalf("SubmitDeliverable deal4 failed: %v", err)
	}

	// Advance clock past 7-day autoAcceptAt -> deal4 auto-accepts; deal3 stays disputed!
	sweep, err := st.AutoAcceptOverdueDeals(ctx, now+17000+8*millisPerDay, 50)
	if err != nil || sweep.Scanned != 1 || sweep.Accepted != 1 || sweep.Failed != 0 {
		t.Fatalf("AutoAcceptOverdueDeals unexpected summary: %+v err=%v", sweep, err)
	}
	d4After, err := st.GetDeal(ctx, deal4.DealID)
	if err != nil || d4After.Status != api.DealStatusAcceptedSettled {
		t.Fatalf("expected deal4 accepted_settled, got %+v err=%v", d4After, err)
	}
	if got := settle.Balance("creator-4", "CNY"); got != 22500 {
		t.Fatalf("expected creator-4 wallet 22500 (90%% of 25000), got %d", got)
	}

	// Admin resolves disputed deal3 with refund -> 40000 refunded to brand-1.
	resolved, err := st.ResolveDisputedDeal(ctx, api.ResolveDealInput{
		DealID:         deal3.DealID,
		AdminAccountID: "admin-1",
		Action:         api.ResolveActionRefund,
		Note:           "Deliverable failed brief terms",
		Now:            now + 20000,
	})
	if err != nil || resolved.Deal.Status != api.DealStatusRefunded {
		t.Fatalf("ResolveDisputedDeal failed: %+v err=%v", resolved, err)
	}
	// Brand started with 200000, paid 50000 (deal1) + 25000 (deal4), deal2 & deal3 refunded -> 125000!
	if got := settle.Balance("brand-1", "CNY"); got != 125000 {
		t.Fatalf("expected final brand balance 125000, got %d", got)
	}
	if len(notifs.events) == 0 {
		t.Fatal("expected lifecycle notifications to be emitted")
	}

	// Verify maintenance index inspection succeeds cleanly on live collections.
	insp := maintenance.Inspection(db)
	findings, err := insp.Inspect(ctx)
	if err != nil || len(findings) == 0 {
		t.Fatalf("maintenance Inspection failed: findings=%d err=%v", len(findings), err)
	}
	for _, f := range findings {
		if !f.Valid() {
			t.Fatalf("invalid finding: %+v", f)
		}
		if f.Class == "index.missing" {
			t.Fatalf("unexpected missing index finding: %+v", f)
		}
	}
}

func TestNativeCampaignBudgetExhaustionRefundFreqCapSuppressionAndNegativeFeedback(t *testing.T) {
	ctx, db, st, settle, clk, cfg, refs, _ := newTestEnv(t)
	now := clk.Now().UnixMilli()
	cfg.SetJSON(`{"impressionSigningSecret":"test-hmac-secret-key","adInjectEveryNOrganic":3,"maxAdsPerPage":2,"defaultViewerDailyCapPerCampaign":2,"defaultViewerDailyTotalCap":3}`)

	settle.CreditWallet("adv-1", "CNY", 50000)

	// 1. Create pending_review campaign and reject -> full frozen budget refunded!
	rejCamp, err := st.CreateCampaign(ctx, api.CreateCampaignInput{
		AdvertiserAccountID: "adv-1",
		AdvertiserUID:       3001,
		Title:               "Rejected Draft Campaign",
		CreativeTitle:       "Try Our Synth",
		CoverKey:            "promo/cover-rej.webp",
		LandingURL:          "https://example.com/synth",
		BillingModel:        api.BillingModelCPM,
		BidCents:            1000,
		BudgetCents:         5000,
		Currency:            "CNY",
		Now:                 now,
	})
	if err != nil || rejCamp.Status != api.CampaignStatusPendingReview {
		t.Fatalf("CreateCampaign(rej) failed: %+v err=%v", rejCamp, err)
	}
	if settle.Balance("adv-1", "CNY") != 45000 {
		t.Fatalf("expected 45000 after freezing 5000, got %d", settle.Balance("adv-1", "CNY"))
	}
	rejRes, err := st.RejectCampaign(ctx, rejCamp.CampaignID, "admin-1", "Misleading copy", now+1000)
	if err != nil || rejRes.Campaign.Status != api.CampaignStatusRejected || rejRes.RefundedCents != 5000 {
		t.Fatalf("RejectCampaign failed: %+v err=%v", rejRes, err)
	}
	if settle.Balance("adv-1", "CNY") != 50000 {
		t.Fatalf("expected full 50000 restored after reject, got %d", settle.Balance("adv-1", "CNY"))
	}

	// 2. Create two campaigns (CPC campaign-1 with 1000 budget, 300/click -> max 3 clicks = 900 spent, remaining 100 < 300 -> exhausted!).
	camp1, err := st.CreateCampaign(ctx, api.CreateCampaignInput{
		AdvertiserAccountID: "adv-1",
		AdvertiserUID:       3001,
		Title:               "Headphone CPC Launch",
		TargetKind:          "video",
		TargetID:            "promo-vid-1",
		CreativeTitle:       "Studio Monitors 2026",
		CreativeSummary:     "Zero-latency reference audio.",
		CoverKey:            "promo/cover-1.webp",
		LandingURL:          "/video/promo-vid-1",
		BillingModel:        api.BillingModelCPC,
		BidCents:            300,
		BudgetCents:         1000,
		Currency:            "CNY",
		TargetPartitions:    []string{"music", "tech"},
		TargetTags:          []string{"audio", "gear"},
		TargetKinds:         []string{"video"},
		DailyCapPerViewer:   2,
		Now:                 now,
	})
	if err != nil {
		t.Fatalf("CreateCampaign(camp1) failed: %v", err)
	}
	camp2, err := st.CreateCampaign(ctx, api.CreateCampaignInput{
		AdvertiserAccountID: "adv-1",
		AdvertiserUID:       3001,
		Title:               "Keyboard CPM Launch",
		TargetKind:          "article",
		TargetID:            "promo-art-2",
		CreativeTitle:       "Custom Mechanical Switches",
		CreativeSummary:     "Tactile acoustic build guide.",
		CoverKey:            "promo/cover-2.webp",
		LandingURL:          "https://example.com/keebs",
		BillingModel:        api.BillingModelCPM,
		BidCents:            2000, // 2 cents per impression
		BudgetCents:         2000,
		Currency:            "CNY",
		TargetPartitions:    []string{"tech"},
		TargetTags:          []string{"keyboard"},
		DailyCapPerViewer:   2,
		Now:                 now,
	})
	if err != nil {
		t.Fatalf("CreateCampaign(camp2) failed: %v", err)
	}
	if len(refs.attached) < 2 {
		t.Fatalf("expected cover asset references attached, got %+v", refs.attached)
	}

	// Approve both campaigns.
	if _, err := st.ApproveCampaign(ctx, camp1.CampaignID, "admin-1", now+2000); err != nil {
		t.Fatalf("ApproveCampaign camp1: %v", err)
	}
	if _, err := st.ApproveCampaign(ctx, camp2.CampaignID, "admin-1", now+2000); err != nil {
		t.Fatalf("ApproveCampaign camp2: %v", err)
	}

	organic := []string{"video:o1", "video:o2", "video:o3", "video:o4", "video:o5", "video:o6"}

	// Youth-mode suppression -> strictly empty!
	if slots, err := st.SelectSlots(ctx, api.PromotionRequest{
		Surface:         api.SurfaceForYou,
		ViewerAccountID: "viewer-youth",
		Partition:       "tech",
		YouthOnly:       true,
		OrganicKeys:     organic,
	}); err != nil || len(slots) != 0 {
		t.Fatalf("youth mode must suppress all ads, got %+v err=%v", slots, err)
	}

	// VIP suppression -> strictly empty!
	if slots, err := st.SelectSlots(ctx, api.PromotionRequest{
		Surface:         api.SurfaceForYou,
		ViewerAccountID: "viewer-vip",
		Partition:       "tech",
		ViewerIsVIP:     true,
		OrganicKeys:     organic,
	}); err != nil || len(slots) != 0 {
		t.Fatalf("VIP mode must suppress all ads, got %+v err=%v", slots, err)
	}

	// Too few organic items (< adInjectEveryNOrganic=3) -> empty!
	if slots, err := st.SelectSlots(ctx, api.PromotionRequest{
		Surface:         api.SurfaceForYou,
		ViewerAccountID: "viewer-1",
		Partition:       "tech",
		OrganicKeys:     []string{"video:o1", "video:o2"},
	}); err != nil || len(slots) != 0 {
		t.Fatalf("insufficient organic items must return empty, got %+v err=%v", slots, err)
	}

	// Normal viewer-1 gets 2 slots at deterministic InsertIndex 3 and 6 (higher bid camp2=2000 first, camp1=300 second).
	slots1, err := st.SelectSlots(ctx, api.PromotionRequest{
		Surface:         api.SurfaceForYou,
		ViewerAccountID: "viewer-1",
		Partition:       "tech",
		OrganicKeys:     organic,
	})
	if err != nil || len(slots1) != 2 {
		t.Fatalf("expected 2 promoted slots, got %d err=%v", len(slots1), err)
	}
	if slots1[0].InsertIndex != 3 || slots1[1].InsertIndex != 6 {
		t.Fatalf("unexpected insert indexes: %d, %d", slots1[0].InsertIndex, slots1[1].InsertIndex)
	}
	if slots1[0].Badge != api.BadgeSponsored || slots1[0].DisclosureText != "推广" || slots1[0].ImpressionToken == "" {
		t.Fatalf("missing mandatory badge/disclosure/token: %+v", slots1[0])
	}

	// Daily total cap is 3 for viewer-1; second page fetch can only emit 1 slot (2 + 1 = 3), third page emits 0!
	slots2, err := st.SelectSlots(ctx, api.PromotionRequest{
		Surface:         api.SurfaceForYou,
		ViewerAccountID: "viewer-1",
		Partition:       "tech",
		OrganicKeys:     organic,
	})
	if err != nil || len(slots2) != 1 {
		t.Fatalf("expected 1 slot before hitting daily total cap=3, got %d err=%v", len(slots2), err)
	}
	slots3, err := st.SelectSlots(ctx, api.PromotionRequest{
		Surface:         api.SurfaceForYou,
		ViewerAccountID: "viewer-1",
		Partition:       "tech",
		OrganicKeys:     organic,
	})
	if err != nil || len(slots3) != 0 {
		t.Fatalf("expected 0 slots after hitting daily total cap=3, got %d err=%v", len(slots3), err)
	}

	// Negative feedback hiding: viewer-2 hides camp2's creative -> only camp1 is served; then hides advertiser -> 0 slots!
	fb, err := st.AddNegativeFeedback(ctx, api.CreateFeedbackInput{
		ViewerAccountID: "viewer-2",
		Scope:           api.FeedbackScopeCreative,
		TargetValue:     camp2.CreativeID,
		Reason:          "Not interested",
		Now:             now + 3000,
	})
	if err != nil {
		t.Fatalf("AddNegativeFeedback failed: %v", err)
	}
	v2Slots, err := st.SelectSlots(ctx, api.PromotionRequest{
		Surface:         api.SurfaceForYou,
		ViewerAccountID: "viewer-2",
		Partition:       "tech",
		OrganicKeys:     organic,
	})
	if err != nil || len(v2Slots) != 1 || v2Slots[0].CampaignID != camp1.CampaignID {
		t.Fatalf("expected only camp1 after hiding camp2 creative, got %+v err=%v", v2Slots, err)
	}
	if _, err := st.AddNegativeFeedback(ctx, api.CreateFeedbackInput{
		ViewerAccountID: "viewer-2",
		Scope:           api.FeedbackScopeAdvertiser,
		TargetValue:     "3001",
		Now:             now + 4000,
	}); err != nil {
		t.Fatalf("AddNegativeFeedback advertiser failed: %v", err)
	}
	v2Hidden, err := st.SelectSlots(ctx, api.PromotionRequest{
		Surface:         api.SurfaceForYou,
		ViewerAccountID: "viewer-2",
		Partition:       "tech",
		OrganicKeys:     organic,
	})
	if err != nil || len(v2Hidden) != 0 {
		t.Fatalf("expected 0 slots after hiding advertiser, got %+v err=%v", v2Hidden, err)
	}
	if err := st.DeleteNegativeFeedback(ctx, "viewer-2", fb.FeedbackID); err != nil {
		t.Fatalf("DeleteNegativeFeedback failed: %v", err)
	}

	// 3. Event recording, signed token replay prevention, and budget exhaustion!
	// Tampered token rejected.
	if _, err := st.RecordEvent(ctx, api.RecordEventInput{
		ImpressionToken: "v1.bad.sig",
		EventType:       api.EventTypeImpression,
		Now:             now + 5000,
	}); !errors.Is(err, api.ErrInvalidImpressionTok) {
		t.Fatalf("expected ErrInvalidImpressionTok, got %v", err)
	}

	// Wrong authenticated viewer rejected.
	if _, err := st.RecordEvent(ctx, api.RecordEventInput{
		ImpressionToken: slots1[0].ImpressionToken,
		EventType:       api.EventTypeImpression,
		ViewerAccountID: "someone-else",
		Now:             now + 5000,
	}); !errors.Is(err, api.ErrInvalidImpressionTok) {
		t.Fatalf("expected ErrInvalidImpressionTok for mismatched viewer, got %v", err)
	}

	// Valid CPM impression on camp2 charges 2 cents; replay returns Deduplicated=true, ChargedCents=0!
	ev1, err := st.RecordEvent(ctx, api.RecordEventInput{
		ImpressionToken: slots1[0].ImpressionToken,
		EventType:       api.EventTypeImpression,
		ViewerAccountID: "viewer-1",
		Now:             now + 5000,
	})
	if err != nil || !ev1.Recorded || ev1.Deduplicated || ev1.ChargedCents != 2 || ev1.RemainingBudgetCent != 1998 {
		t.Fatalf("unexpected CPM impression outcome: %+v err=%v", ev1, err)
	}
	evReplay, err := st.RecordEvent(ctx, api.RecordEventInput{
		ImpressionToken: slots1[0].ImpressionToken,
		EventType:       api.EventTypeImpression,
		ViewerAccountID: "viewer-1",
		Now:             now + 5100,
	})
	if err != nil || !evReplay.Deduplicated || evReplay.ChargedCents != 0 || evReplay.RemainingBudgetCent != 1998 {
		t.Fatalf("replay must be deduplicated with 0 charge, got %+v err=%v", evReplay, err)
	}

	// Concurrent CPC click storm against camp1 (budget=1000, bid=300 -> strictly 3 clicks succeed = 900 spent, auto-exhausted!).
	tokens := make([]string, 8)
	for i := range 8 {
		tok, err := token.Sign("test-hmac-secret-key", token.Claims{
			TokenID:         fmt.Sprintf("race-tok-%d", i),
			CampaignID:      camp1.CampaignID,
			CreativeID:      camp1.CreativeID,
			ViewerAccountID: fmt.Sprintf("clicker-%d", i),
			BillingModel:    api.BillingModelCPC,
			BidCents:        300,
			IssuedAt:        now,
			ExpiresAt:       now + impressionTokenTTLMs,
		})
		if err != nil {
			t.Fatalf("Sign race token: %v", err)
		}
		tokens[i] = tok
	}
	var chargedEvents atomic.Int64
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			res, rErr := st.RecordEvent(ctx, api.RecordEventInput{
				ImpressionToken: tokens[idx],
				EventType:       api.EventTypeClick,
				ViewerAccountID: fmt.Sprintf("clicker-%d", idx),
				Now:             now + 6000,
			})
			if rErr == nil && res.ChargedCents == 300 {
				chargedEvents.Add(1)
			}
		}(i)
	}
	wg.Wait()

	if got := chargedEvents.Load(); got != 3 {
		t.Fatalf("expected strictly 3 charged clicks (900/1000 cents), got %d", got)
	}
	c1After, err := st.GetCampaign(ctx, camp1.CampaignID)
	if err != nil || c1After.SpentCents != 900 || c1After.Status != api.CampaignStatusExhausted {
		t.Fatalf("expected camp1 spent=900 exhausted, got %+v err=%v", c1After, err)
	}

	// Complete camp2 (budget=2000, spent=2 -> 1998 unspent refunded) with transient refund failure retry safety!
	settle.mu.Lock()
	settle.failNextRef = true
	settle.mu.Unlock()
	if _, err := st.CompleteCampaign(ctx, camp2.CampaignID, "adv-1", now+7000); !errors.Is(err, api.ErrSettlementUnavailable) {
		t.Fatalf("expected ErrSettlementUnavailable on transient refund failure, got %v", err)
	}
	compRes, err := st.CompleteCampaign(ctx, camp2.CampaignID, "adv-1", now+7500)
	if err != nil || compRes.Campaign.Status != api.CampaignStatusCompleted || compRes.RefundedCents != 1998 {
		t.Fatalf("retry CompleteCampaign failed: %+v err=%v", compRes, err)
	}
	// Complete camp1 too to refund remaining 100 unspent cents.
	comp1, err := st.CompleteCampaign(ctx, camp1.CampaignID, "adv-1", now+8000)
	if err != nil || comp1.RefundedCents != 100 {
		t.Fatalf("CompleteCampaign camp1 failed: %+v err=%v", comp1, err)
	}
	// adv-1 started with 50000, spent 900 (camp1) + 2 (camp2) = 902 -> balance must be exactly 49098!
	if got := settle.Balance("adv-1", "CNY"); got != 49098 {
		t.Fatalf("expected advertiser balance 49098, got %d", got)
	}

	// 4. Analytics collector, AssetReader, Export & Cleanup.
	metrics, err := st.CollectAnalytics(ctx, utcDayKey(now))
	if err != nil {
		t.Fatalf("CollectAnalytics failed: %v", err)
	}
	if metrics["promotions.events.daily_spend_cents"] != 902 || metrics["promotions.revenue.gross_cents"] != 902 {
		t.Fatalf("unexpected analytics metrics: %+v", metrics)
	}

	var assetUses []media.Use
	reader := AssetReader{Store: db}
	if err := reader.AssetUses(ctx, 10, func(page media.Page) error {
		assetUses = append(assetUses, page.Uses...)
		return nil
	}); err != nil {
		t.Fatalf("AssetUses failed: %v", err)
	}
	if len(assetUses) < 3 {
		t.Fatalf("expected at least 3 cover asset uses, got %d", len(assetUses))
	}

	exp, err := st.ExportAccountData(ctx, "adv-1")
	if err != nil || len(exp.Campaigns) != 3 {
		t.Fatalf("ExportAccountData unexpected: %+v err=%v", exp, err)
	}
	if err := st.CleanupAccountData(ctx, "viewer-2"); err != nil {
		t.Fatalf("CleanupAccountData failed: %v", err)
	}
	remFB, err := st.ListNegativeFeedback(ctx, "viewer-2")
	if err != nil || len(remFB) != 0 {
		t.Fatalf("expected viewer-2 feedback cleared after cleanup, got %+v err=%v", remFB, err)
	}
}

func TestDatastoreOutboxDealAcceptedAndAtomicRollback(t *testing.T) {
	ctx, ds, st, settle, clk, _, _, _ := newTestEnv(t)
	events := &captureEvents{}
	st.Events = events
	now := clk.Now().UnixMilli()

	settle.CreditWallet("ev-brand", "CNY", 500000)
	brief, err := st.CreateBrief(ctx, api.CreateBriefInput{
		BrandAccountID: "ev-brand", BrandUID: 8001, BrandName: "Outbox Brand",
		Title: "Outbox Brief", Description: "Verify atomic outbox emission",
		BudgetMinCents: 10000, BudgetMaxCents: 50000, Currency: "CNY", Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}

	seedSubmittedDeal := func(creatorID, workID string, offset int64) api.BrandDeal {
		t.Helper()
		d, err := st.SubmitQuote(ctx, api.SubmitQuoteInput{
			BriefID: brief.BriefID, CreatorAccountID: creatorID, CreatorUID: 8100, QuotedCents: 20000, Now: now + offset,
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.FundDeal(ctx, d.DealID, "ev-brand", now+offset+100); err != nil {
			t.Fatal(err)
		}
		if _, err := st.SubmitDeliverable(ctx, api.SubmitDeliverableInput{
			DealID: d.DealID, CreatorAccountID: creatorID, WorkKind: "video", WorkID: workID, Now: now + offset + 200,
		}); err != nil {
			t.Fatal(err)
		}
		return d
	}

	// 1. AcceptDeliverable emits commerce.deal.accepted inside WithinTx.
	d1 := seedSubmittedDeal("ev-creator-1", "ev-vid-1", 1000)
	if _, err := st.AcceptDeliverable(ctx, d1.DealID, "ev-brand", now+2000); err != nil {
		t.Fatal(err)
	}
	n, allInTx := events.count("commerce.deal.accepted")
	if n != 1 || !allInTx {
		t.Fatalf("expected 1 in-tx commerce.deal.accepted after AcceptDeliverable, got count=%d inTx=%v", n, allInTx)
	}

	// 2. AutoAcceptOverdueDeals emits commerce.deal.accepted inside WithinTx.
	d2 := seedSubmittedDeal("ev-creator-2", "ev-vid-2", 3000)
	if summary, err := st.AutoAcceptOverdueDeals(ctx, now+3200+8*millisPerDay, 50); err != nil || summary.Accepted != 1 {
		t.Fatalf("AutoAcceptOverdueDeals failed: %+v err=%v", summary, err)
	}
	n, allInTx = events.count("commerce.deal.accepted")
	if n != 2 || !allInTx {
		t.Fatalf("expected 2 in-tx commerce.deal.accepted after AutoAcceptOverdueDeals, got count=%d inTx=%v", n, allInTx)
	}
	_ = d2

	// 3. ResolveDisputedDeal(release) emits commerce.deal.accepted inside WithinTx.
	d3 := seedSubmittedDeal("ev-creator-3", "ev-vid-3", 5000)
	if _, err := st.DisputeDeal(ctx, d3.DealID, "ev-brand", "check metrics", now+5500); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ResolveDisputedDeal(ctx, api.ResolveDealInput{
		DealID: d3.DealID, AdminAccountID: "ev-admin", Action: api.ResolveActionRelease, Note: "approved", Now: now + 6000,
	}); err != nil {
		t.Fatal(err)
	}
	n, allInTx = events.count("commerce.deal.accepted")
	if n != 3 || !allInTx {
		t.Fatalf("expected 3 in-tx commerce.deal.accepted after ResolveDisputedDeal(release), got count=%d inTx=%v", n, allInTx)
	}

	// Verify all emitted payloads are valid JSON.
	for _, it := range events.items {
		var m map[string]any
		if err := json.Unmarshal(it.Event.Payload, &m); err != nil {
			t.Fatalf("invalid JSON payload for topic %s: %v", it.Event.Topic, err)
		}
	}

	// 4. Outbox failure rolls back deal acceptance status atomically.
	d4 := seedSubmittedDeal("ev-creator-4", "ev-vid-4", 7000)
	boom := errors.New("outbox unavailable")
	events.mu.Lock()
	events.failOn = "commerce.deal.accepted"
	events.failErr = boom
	events.mu.Unlock()
	if _, err := st.AcceptDeliverable(ctx, d4.DealID, "ev-brand", now+8000); !errors.Is(err, boom) {
		t.Fatalf("expected outbox error %v, got %v", boom, err)
	}
	afterRB, err := st.GetDeal(ctx, d4.DealID)
	if err != nil || afterRB.Status != api.DealStatusSubmitted {
		t.Fatalf("expected deal status rolled back to submitted, got %+v err=%v", afterRB, err)
	}
	_ = ds
}
