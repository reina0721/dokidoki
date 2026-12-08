package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/ledger"
)

type muxRoutes struct {
	mux    *http.ServeMux
	routes map[string]transport.Route
}

func newMuxRoutes() *muxRoutes {
	return &muxRoutes{mux: http.NewServeMux(), routes: map[string]transport.Route{}}
}

func (m *muxRoutes) AddRoute(rt transport.Route) error {
	m.routes[rt.ID] = rt
	m.mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	return nil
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

type fakeGuard struct {
	mu         sync.Mutex
	principal  *access.Principal
	allowAdmin bool
}

func (g *fakeGuard) setPrincipal(p *access.Principal, admin bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.principal = p
	g.allowAdmin = admin
}

func (g *fakeGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		p := g.principal
		g.mu.Unlock()
		next(w, r, p)
	}
}
func (g *fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		p := g.principal
		g.mu.Unlock()
		if p == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r, *p)
	}
}
func (g *fakeGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(next)
}
func (g *fakeGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		p := g.principal
		okAdmin := g.allowAdmin
		g.mu.Unlock()
		if p == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !okAdmin {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next(w, r, *p)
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
func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}
func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if spec.RetryAfter > 0 {
		w.Header().Set("Retry-After", "5")
	}
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{
		Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message, Details: spec.Details},
	})
}
func (stubResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type denyAdmission struct{}

func (denyAdmission) Begin(context.Context, admission.Class, admission.Subject) (func(), bool) {
	return func() {}, false
}
func (denyAdmission) AllowOrigin(context.Context, admission.Class) bool { return true }

type captureAudit struct {
	mu     sync.Mutex
	events []audit.Event
}

func (c *captureAudit) Record(_ context.Context, ev audit.Event) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events = append(c.events, ev)
	return nil
}

type stubAccounts map[int64]AccountSummary

func (s stubAccounts) ByAccountID(_ context.Context, id string) (AccountSummary, bool, error) {
	for _, v := range s {
		if v.AccountID == id {
			return v, true, nil
		}
	}
	return AccountSummary{}, false, nil
}
func (s stubAccounts) ByUID(_ context.Context, uid int64) (AccountSummary, bool, error) {
	v, ok := s[uid]
	return v, ok, nil
}
func (s stubAccounts) BatchByAccountIDs(_ context.Context, ids []string) (map[string]AccountSummary, error) {
	out := map[string]AccountSummary{}
	for _, id := range ids {
		for _, v := range s {
			if v.AccountID == id {
				out[id] = v
			}
		}
	}
	return out, nil
}
func (s stubAccounts) BatchByUIDs(_ context.Context, uids []int64) (map[int64]AccountSummary, error) {
	out := map[int64]AccountSummary{}
	for _, u := range uids {
		if v, ok := s[u]; ok {
			out[u] = v
		}
	}
	return out, nil
}

type fakeJobs struct {
	mu       sync.Mutex
	enqueued []jobs.Request
	dedupes  map[string]bool
}

func (f *fakeJobs) Enqueue(_ context.Context, req jobs.Request) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.dedupes == nil {
		f.dedupes = map[string]bool{}
	}
	if req.DedupeKey != "" && f.dedupes[req.DedupeKey] {
		return "", jobs.ErrDuplicateJob
	}
	f.dedupes[req.DedupeKey] = true
	f.enqueued = append(f.enqueued, req)
	return fmt.Sprintf("job-%d", len(f.enqueued)), nil
}
func (f *fakeJobs) CancelByDedupe(context.Context, string) error { return nil }
func (f *fakeJobs) GetStatus(context.Context, string) (jobs.Record, bool, error) {
	return jobs.Record{}, false, nil
}

// memStore is a concurrency-safe in-memory api.Store mirroring every invariant of GrowthStore for fast L1 tests.
type memStore struct {
	api.CoinEscrow
	mu            sync.Mutex
	seq           int64
	cfg           config.Settings
	accounts      map[string]*api.GrowthAccount
	expLedger     []api.ExpLedgerEntry
	dailyExp      map[string]int64
	questions     map[string]*api.QuizQuestion
	sessions      map[string]*api.QuizSession
	checkins      map[string]*api.CheckinRecord
	tasks         map[string]*api.TaskDef
	taskProgress  map[string]*api.TaskProgressView
	coinAccounts  map[string]*api.CoinBalance
	coinJournal   []api.CoinJournalEntry
	coinIdem      map[string]api.CoinJournalEntry
	fanclubs      map[string]*api.Fanclub
	fanclubMems   map[string]*api.FanclubMember
	annualReports map[string]api.AnnualReport
}

func newMemStore() *memStore {
	return &memStore{
		cfg:           config.Defaults(),
		accounts:      map[string]*api.GrowthAccount{},
		dailyExp:      map[string]int64{},
		questions:     map[string]*api.QuizQuestion{},
		sessions:      map[string]*api.QuizSession{},
		checkins:      map[string]*api.CheckinRecord{},
		tasks:         map[string]*api.TaskDef{},
		taskProgress:  map[string]*api.TaskProgressView{},
		coinAccounts:  map[string]*api.CoinBalance{},
		coinIdem:      map[string]api.CoinJournalEntry{},
		fanclubs:      map[string]*api.Fanclub{},
		fanclubMems:   map[string]*api.FanclubMember{},
		annualReports: map[string]api.AnnualReport{},
	}
}

func (m *memStore) nextID(prefix string) string {
	m.seq++
	return fmt.Sprintf("%s-%d", prefix, m.seq)
}

func (m *memStore) ensureAcct(accountID string, uid int64) *api.GrowthAccount {
	a, ok := m.accounts[accountID]
	if !ok {
		a = &api.GrowthAccount{
			AccountID:          accountID,
			UID:                uid,
			UnlockedPartitions: []string{},
		}
		m.accounts[accountID] = a
	}
	if uid > 0 && a.UID == 0 {
		a.UID = uid
	}
	return a
}

func (m *memStore) applyExpLocked(accountID string, uid int64, action string, delta int64, refID, reason string, now int64) (int, int, int64, string) {
	a := m.ensureAcct(accountID, uid)
	prev := ledger.ComputeLevel(a.TotalExp, m.cfg.LevelThresholds)
	a.TotalExp += delta
	if a.TotalExp < 0 {
		a.TotalExp = 0
	}
	a.Level = ledger.ComputeLevel(a.TotalExp, m.cfg.LevelThresholds)
	a.UpdatedAt = now
	evID := m.nextID("exp")
	m.expLedger = append(m.expLedger, api.ExpLedgerEntry{
		EventID: evID, AccountID: accountID, Action: action, Amount: delta,
		DayKey: ledger.UTCDateString(now), RefID: refID, BalanceAfter: a.TotalExp, LevelAfter: a.Level, Reason: reason, CreatedAt: now,
	})
	return prev, a.Level, a.TotalExp, evID
}

func (m *memStore) AwardExp(_ context.Context, accountID, action, refID string, now int64) (api.ExpAwardResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	act := api.NormalizeSlug(action)
	base, ok := m.cfg.ExpPerAction[act]
	if !ok || base <= 0 {
		return api.ExpAwardResult{}, api.ErrInvalidExpAction
	}
	capVal := m.cfg.DailyExpCaps[act]
	day := ledger.UTCDateString(now)
	dKey := accountID + "|" + day + "|" + act
	earned := m.dailyExp[dKey]
	a := m.ensureAcct(accountID, 0)
	if capVal > 0 && earned >= capVal {
		return api.ExpAwardResult{TotalExp: a.TotalExp, Level: a.Level, PreviousLevel: a.Level, Capped: true}, nil
	}
	grant := base
	if capVal > 0 {
		grant = min(base, capVal-earned)
	}
	m.dailyExp[dKey] = earned + grant
	prev, lvl, total, _ := m.applyExpLocked(accountID, 0, act, grant, refID, "", now)
	rem := max(capVal-(earned+grant), 0)
	return api.ExpAwardResult{Awarded: grant, TotalExp: total, Level: lvl, PreviousLevel: prev, Promoted: lvl > prev, DailyRemaining: rem, Capped: capVal > 0 && rem == 0}, nil
}

func (m *memStore) GetAccountLevel(_ context.Context, accountID string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a, ok := m.accounts[accountID]; ok {
		return ledger.ComputeLevel(a.TotalExp, m.cfg.LevelThresholds), nil
	}
	return 0, nil
}

func (m *memStore) GetAccount(_ context.Context, accountID string, uid int64, now int64) (api.GrowthAccount, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.ensureAcct(accountID, uid)
	lvl := ledger.ComputeLevel(a.TotalExp, m.cfg.LevelThresholds)
	next, toNext := ledger.NextLevelThreshold(a.TotalExp, lvl, m.cfg.LevelThresholds)
	today := ledger.UTCDateString(now)
	earned := map[string]int64{}
	prefix := accountID + "|" + today + "|"
	for k, v := range m.dailyExp {
		if strings.HasPrefix(k, prefix) {
			earned[strings.TrimPrefix(k, prefix)] = v
		}
	}
	caps := map[string]int64{}
	maps.Copy(caps, m.cfg.DailyExpCaps)
	out := *a
	out.Level = lvl
	out.NextLevelExp = next
	out.ExpToNextLevel = toNext
	out.UnlockedPartitions = slices.Clone(a.UnlockedPartitions)
	out.DailyEarnedToday = earned
	out.DailyCaps = caps
	return out, nil
}

func (m *memStore) GetPublicLevel(ctx context.Context, accountID string, uid int64, now int64) (api.PublicLevelBadge, error) {
	medals, _ := m.BatchEquippedMedals(ctx, []string{accountID})
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.ensureAcct(accountID, uid)
	var med *api.EquippedFanMedal
	if v, ok := medals[accountID]; ok {
		cp := v
		med = &cp
	}
	return api.PublicLevelBadge{
		AccountID: accountID, UID: a.UID, Level: ledger.ComputeLevel(a.TotalExp, m.cfg.LevelThresholds),
		TotalExp: a.TotalExp, IsFormalMember: a.IsFormalMember, UnlockedPartitions: slices.Clone(a.UnlockedPartitions), EquippedMedal: med,
	}, nil
}

func (m *memStore) ListExpLedger(_ context.Context, q api.ExpLedgerQuery) ([]api.ExpLedgerEntry, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var filtered []api.ExpLedgerEntry
	for i := len(m.expLedger) - 1; i >= 0; i-- {
		e := m.expLedger[i]
		if e.AccountID == q.AccountID && (q.Action == "" || e.Action == q.Action) {
			filtered = append(filtered, e)
		}
	}
	return filtered, int64(len(filtered)), nil
}

func (m *memStore) AdminAdjustExp(_ context.Context, in api.AdminAdjustExpInput) (api.AdminAdjustExpOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	prev, lvl, total, evID := m.applyExpLocked(in.TargetAccountID, in.TargetUID, api.ExpActionAdminAdjust, in.Delta, in.AdminAccountID, in.Reason, in.Now)
	return api.AdminAdjustExpOutcome{
		AccountID: in.TargetAccountID, UID: in.TargetUID, Delta: in.Delta, TotalExp: total, PreviousLevel: prev, Level: lvl, EventID: evID, Reason: in.Reason, AdjustedAt: in.Now,
	}, nil
}

func (m *memStore) CreateQuizQuestion(_ context.Context, in api.CreateQuizQuestionInput) (api.QuizQuestion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cat := api.NormalizeSlug(in.Category)
	if !api.ValidCategorySlug(cat) {
		return api.QuizQuestion{}, api.ErrInvalidQuizCategory
	}
	if strings.TrimSpace(in.Prompt) == "" || len(in.Options) < 2 || in.CorrectIndex < 0 || in.CorrectIndex >= len(in.Options) {
		return api.QuizQuestion{}, api.ErrInvalidInput
	}
	q := &api.QuizQuestion{
		QuestionID: m.nextID("qq"), Category: cat, Prompt: in.Prompt, Options: slices.Clone(in.Options),
		CorrectIndex: in.CorrectIndex, Difficulty: api.QuizDifficultyMedium, Active: in.Active, CreatedAt: in.Now, UpdatedAt: in.Now,
	}
	m.questions[q.QuestionID] = q
	return *q, nil
}

func (m *memStore) UpdateQuizQuestion(_ context.Context, in api.UpdateQuizQuestionInput) (api.QuizQuestion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	q, ok := m.questions[in.QuestionID]
	if !ok {
		return api.QuizQuestion{}, api.ErrQuizQuestionNotFound
	}
	if in.Prompt != nil {
		q.Prompt = *in.Prompt
	}
	if in.Active != nil {
		q.Active = *in.Active
	}
	q.UpdatedAt = in.Now
	return *q, nil
}

func (m *memStore) DeleteQuizQuestion(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.questions[id]; !ok {
		return api.ErrQuizQuestionNotFound
	}
	delete(m.questions, id)
	return nil
}

func (m *memStore) ListQuizQuestions(_ context.Context, q api.ListQuizQuestionsQuery) ([]api.QuizQuestion, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.QuizQuestion
	for _, item := range m.questions {
		if q.Category != "" && item.Category != q.Category {
			continue
		}
		if q.Active != nil && item.Active != *q.Active {
			continue
		}
		out = append(out, *item)
	}
	return out, int64(len(out)), nil
}

func (m *memStore) CreateQuizSession(_ context.Context, accountID string, uid int64, category string, now int64) (api.QuizSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var pool []api.QuizQuestion
	for _, q := range m.questions {
		if q.Category == category && q.Active {
			pool = append(pool, *q)
		}
	}
	if len(pool) == 0 {
		return api.QuizSession{}, api.ErrQuizBankEmpty
	}
	sel, err := ledger.SelectRandomQuestions(pool, m.cfg.QuizQuestionCount)
	if err != nil {
		return api.QuizSession{}, err
	}
	ids := make([]string, len(sel))
	for i, q := range sel {
		ids[i] = q.QuestionID
	}
	s := &api.QuizSession{
		SessionID: m.nextID("qs"), AccountID: accountID, UID: uid, Category: category,
		QuestionIDs: ids, Questions: sel, StartedAt: now, ExpiresAt: now + int64(m.cfg.QuizDurationSeconds)*1000,
		TotalCount: len(sel), PassScore: m.cfg.QuizPassScore, Status: api.QuizStatusInProgress,
	}
	m.sessions[s.SessionID] = s
	return *s, nil
}

func (m *memStore) SubmitQuizSession(_ context.Context, in api.SubmitQuizInput) (api.SubmitQuizOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[in.SessionID]
	if !ok || s.AccountID != in.AccountID {
		return api.SubmitQuizOutcome{}, api.ErrQuizSessionNotFound
	}
	if s.Status == api.QuizStatusSubmitted {
		return api.SubmitQuizOutcome{}, api.ErrQuizAlreadySubmitted
	}
	if s.Status == api.QuizStatusExpired || in.Now > s.ExpiresAt {
		s.Status = api.QuizStatusExpired
		return api.SubmitQuizOutcome{}, api.ErrQuizSessionExpired
	}
	qs := make([]api.QuizQuestion, 0, len(s.QuestionIDs))
	for _, id := range s.QuestionIDs {
		if q, exists := m.questions[id]; exists {
			qs = append(qs, *q)
		}
	}
	correct, total, score, passed := ledger.GradeQuiz(qs, in.Answers, s.PassScore)
	s.Status = api.QuizStatusSubmitted
	s.SubmittedAt = in.Now
	s.CorrectCount = correct
	s.TotalCount = total
	s.Score = score
	s.Passed = passed

	a := m.ensureAcct(in.AccountID, in.UID)
	out := api.SubmitQuizOutcome{Session: *s, TotalExp: a.TotalExp, Level: a.Level}
	if passed {
		award := false
		if s.Category == api.QuizCategoryFormalMember && !a.IsFormalMember {
			a.IsFormalMember = true
			out.PromotedFormal = true
			award = true
		} else if s.Category != api.QuizCategoryFormalMember && !slices.Contains(a.UnlockedPartitions, s.Category) {
			a.UnlockedPartitions = append(a.UnlockedPartitions, s.Category)
			out.UnlockedPartition = s.Category
			award = true
		}
		if award {
			_, lvl, tot, _ := m.applyExpLocked(in.AccountID, in.UID, api.ExpActionQuizPass, m.cfg.QuizPassExpReward, s.SessionID, "", in.Now)
			out.ExpAwarded = m.cfg.QuizPassExpReward
			out.TotalExp = tot
			out.Level = lvl
		}
	}
	return out, nil
}

func (m *memStore) ListQuizHistory(_ context.Context, q api.QuizHistoryQuery) ([]api.QuizSession, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.QuizSession
	for _, s := range m.sessions {
		if s.AccountID == q.AccountID && (q.Category == "" || s.Category == q.Category) {
			out = append(out, *s)
		}
	}
	return out, int64(len(out)), nil
}

func (m *memStore) creditCoinLocked(in api.CoinTransferInput) (api.CoinTransferResult, error) {
	if in.Amount <= 0 {
		return api.CoinTransferResult{}, api.ErrInvalidCoinAmount
	}
	if !api.ValidCoinReason(api.NormalizeSlug(in.Reason)) {
		return api.CoinTransferResult{}, api.ErrInvalidCoinReason
	}
	if in.IdempotencyKey != "" {
		if prev, ok := m.coinIdem[in.IdempotencyKey]; ok {
			return api.CoinTransferResult{EntryID: prev.EntryID, TxID: prev.TxID, BalanceAfter: prev.BalanceAfter, Idempotent: true}, nil
		}
	}
	b, ok := m.coinAccounts[in.AccountID]
	if !ok {
		b = &api.CoinBalance{AccountID: in.AccountID}
		m.coinAccounts[in.AccountID] = b
	}
	b.Balance += in.Amount
	b.TotalCredited += in.Amount
	b.Version++
	b.UpdatedAt = in.Now
	debitAcct := in.Counterparty
	if debitAcct == "" {
		debitAcct = api.SystemTreasuryAcct
	}
	entry := api.CoinJournalEntry{
		EntryID: m.nextID("ce"), TxID: m.nextID("tx"), DebitAccount: debitAcct, CreditAccount: in.AccountID,
		AccountID: in.AccountID, Direction: api.CoinDirectionCredit, Amount: in.Amount, Reason: api.NormalizeSlug(in.Reason),
		RefKind: in.RefKind, RefID: in.RefID, BalanceAfter: b.Balance, IdempotencyKey: in.IdempotencyKey, CreatedAt: in.Now,
	}
	m.coinJournal = append(m.coinJournal, entry)
	if in.IdempotencyKey != "" {
		m.coinIdem[in.IdempotencyKey] = entry
	}
	return api.CoinTransferResult{EntryID: entry.EntryID, TxID: entry.TxID, BalanceAfter: b.Balance}, nil
}

func (m *memStore) debitCoinLocked(in api.CoinTransferInput) (api.CoinTransferResult, error) {
	if in.Amount <= 0 {
		return api.CoinTransferResult{}, api.ErrInvalidCoinAmount
	}
	if !api.ValidCoinReason(api.NormalizeSlug(in.Reason)) {
		return api.CoinTransferResult{}, api.ErrInvalidCoinReason
	}
	if in.IdempotencyKey != "" {
		if prev, ok := m.coinIdem[in.IdempotencyKey]; ok {
			return api.CoinTransferResult{EntryID: prev.EntryID, TxID: prev.TxID, BalanceAfter: prev.BalanceAfter, Idempotent: true}, nil
		}
	}
	b, ok := m.coinAccounts[in.AccountID]
	if !ok || b.Balance < in.Amount {
		return api.CoinTransferResult{}, api.ErrInsufficientCoins
	}
	b.Balance -= in.Amount
	b.TotalDebited += in.Amount
	b.Version++
	b.UpdatedAt = in.Now
	creditAcct := in.Counterparty
	if creditAcct == "" {
		creditAcct = api.SystemBurnAcct
	}
	entry := api.CoinJournalEntry{
		EntryID: m.nextID("ce"), TxID: m.nextID("tx"), DebitAccount: in.AccountID, CreditAccount: creditAcct,
		AccountID: in.AccountID, Direction: api.CoinDirectionDebit, Amount: in.Amount, Reason: api.NormalizeSlug(in.Reason),
		RefKind: in.RefKind, RefID: in.RefID, BalanceAfter: b.Balance, IdempotencyKey: in.IdempotencyKey, CreatedAt: in.Now,
	}
	m.coinJournal = append(m.coinJournal, entry)
	if in.IdempotencyKey != "" {
		m.coinIdem[in.IdempotencyKey] = entry
	}
	return api.CoinTransferResult{EntryID: entry.EntryID, TxID: entry.TxID, BalanceAfter: b.Balance}, nil
}

func (m *memStore) Credit(_ context.Context, in api.CoinTransferInput) (api.CoinTransferResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.creditCoinLocked(in)
}

func (m *memStore) Debit(_ context.Context, in api.CoinTransferInput) (api.CoinTransferResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.debitCoinLocked(in)
}

func (m *memStore) GetBalance(_ context.Context, accountID string) (api.CoinBalance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if b, ok := m.coinAccounts[accountID]; ok {
		return *b, nil
	}
	return api.CoinBalance{AccountID: accountID}, nil
}

func (m *memStore) ListCoinLedger(_ context.Context, q api.CoinLedgerQuery) (api.CoinBalance, []api.CoinJournalEntry, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	bal := api.CoinBalance{AccountID: q.AccountID}
	if b, ok := m.coinAccounts[q.AccountID]; ok {
		bal = *b
	}
	var entries []api.CoinJournalEntry
	for i := len(m.coinJournal) - 1; i >= 0; i-- {
		e := m.coinJournal[i]
		if e.AccountID == q.AccountID && (q.Reason == "" || e.Reason == q.Reason) {
			entries = append(entries, e)
		}
	}
	return bal, entries, int64(len(entries)), nil
}

func (m *memStore) SpendCoins(_ context.Context, in api.SpendCoinsInput) (api.SpendCoinsOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	reason := api.NormalizeSlug(in.Reason)
	if !api.ValidSpendReason(reason) {
		return api.SpendCoinsOutcome{}, api.ErrInvalidCoinReason
	}
	if strings.TrimSpace(in.IdempotencyKey) == "" {
		return api.SpendCoinsOutcome{}, api.ErrInvalidIdempotencyKey
	}
	amount := in.Amount
	if reason == api.CoinReasonRename && amount <= 0 {
		amount = m.cfg.RenameCoinCost
	}
	if reason == api.CoinReasonRetroactiveCard && amount <= 0 {
		amount = m.cfg.RetroactiveCardCoinCost
	}
	if amount <= 0 {
		return api.SpendCoinsOutcome{}, api.ErrInvalidCoinAmount
	}
	res, err := m.debitCoinLocked(api.CoinTransferInput{
		AccountID: in.AccountID, Counterparty: api.SystemBurnAcct, Amount: amount, Reason: reason,
		RefKind: in.RefKind, RefID: in.RefID, IdempotencyKey: "spend:" + in.AccountID + ":" + in.IdempotencyKey, Now: in.Now,
	})
	if err != nil {
		return api.SpendCoinsOutcome{}, err
	}
	a := m.ensureAcct(in.AccountID, in.UID)
	if reason == api.CoinReasonRetroactiveCard && !res.Idempotent {
		a.RetroactiveCards++
	}
	return api.SpendCoinsOutcome{
		EntryID: res.EntryID, TxID: res.TxID, Amount: amount, Reason: reason,
		BalanceAfter: res.BalanceAfter, Idempotent: res.Idempotent, RetroactiveCards: a.RetroactiveCards,
	}, nil
}

func (m *memStore) checkinDaysLocked(accountID string) []string {
	var days []string
	for _, r := range m.checkins {
		if r.AccountID == accountID {
			days = append(days, r.DayKey)
		}
	}
	return days
}

func (m *memStore) CheckIn(_ context.Context, accountID string, uid int64, now int64) (api.CheckinOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	today := ledger.UTCDateString(now)
	key := accountID + "|" + today
	a := m.ensureAcct(accountID, uid)
	if _, exists := m.checkins[key]; exists {
		var bal int64
		if b, ok := m.coinAccounts[accountID]; ok {
			bal = b.Balance
		}
		return api.CheckinOutcome{DayKey: today, AlreadyCheckedIn: true, CurrentStreak: a.CurrentStreak, LongestStreak: a.LongestStreak, TotalExp: a.TotalExp, Level: a.Level, CoinBalance: bal}, nil
	}
	days := append(m.checkinDaysLocked(accountID), today)
	cur, longest := ledger.ComputeStreaks(days, today)
	bExp, mExp, bCoin, mCoin := ledger.ComputeCheckinRewards(cur, m.cfg)
	m.checkins[key] = &api.CheckinRecord{
		AccountID: accountID, UID: uid, DayKey: today, MonthKey: today[:7], StreakAfter: cur, ExpAwarded: bExp + mExp, CoinsAwarded: bCoin + mCoin, CreatedAt: now,
	}
	_, lvl, tot, _ := m.applyExpLocked(accountID, uid, api.ExpActionCheckin, bExp+mExp, today, "", now)
	a.CurrentStreak = cur
	a.LongestStreak = longest
	a.LastCheckinDay = today
	cred, err := m.creditCoinLocked(api.CoinTransferInput{
		AccountID: accountID, Amount: bCoin + mCoin, Reason: api.CoinReasonCheckin, RefKind: "checkin", RefID: today, IdempotencyKey: "checkin:" + accountID + ":" + today, Now: now,
	})
	if err != nil {
		return api.CheckinOutcome{}, err
	}
	return api.CheckinOutcome{
		DayKey: today, CurrentStreak: cur, LongestStreak: longest, ExpAwarded: bExp + mExp, MilestoneExp: mExp,
		CoinsAwarded: bCoin + mCoin, MilestoneCoins: mCoin, TotalExp: tot, Level: lvl, CoinBalance: cred.BalanceAfter,
	}, nil
}

func (m *memStore) RetroactiveCheckIn(_ context.Context, in api.RetroactiveCheckinInput) (api.RetroactiveCheckinOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	today := ledger.UTCDateString(in.Now)
	if !ledger.ValidateRetroactiveDay(in.DayKey, today, m.cfg.RetroactiveWindowDays) {
		return api.RetroactiveCheckinOutcome{}, api.ErrInvalidRetroactiveDay
	}
	key := in.AccountID + "|" + in.DayKey
	if _, exists := m.checkins[key]; exists {
		return api.RetroactiveCheckinOutcome{}, api.ErrAlreadyCheckedIn
	}
	a := m.ensureAcct(in.AccountID, in.UID)
	method := api.NormalizeSlug(in.PaymentMethod)
	if method == "" {
		method = api.RetroPayAuto
	}
	var paidWith string
	var coinsSpent, coinBal int64
	if (method == api.RetroPayCard || method == api.RetroPayAuto) && a.RetroactiveCards >= 1 {
		a.RetroactiveCards--
		paidWith = api.RetroPayCard
		if b, ok := m.coinAccounts[in.AccountID]; ok {
			coinBal = b.Balance
		}
	} else if method == api.RetroPayCard {
		return api.RetroactiveCheckinOutcome{}, api.ErrInsufficientRetroactiveCard
	} else {
		deb, err := m.debitCoinLocked(api.CoinTransferInput{
			AccountID: in.AccountID, Amount: m.cfg.RetroactiveCoinCost, Reason: api.CoinReasonRetroactiveCard,
			RefKind: "checkin_retroactive", RefID: in.DayKey, IdempotencyKey: "retro:" + in.AccountID + ":" + in.DayKey, Now: in.Now,
		})
		if err != nil {
			return api.RetroactiveCheckinOutcome{}, err
		}
		paidWith = api.RetroPayCoins
		coinsSpent = m.cfg.RetroactiveCoinCost
		coinBal = deb.BalanceAfter
	}
	days := append(m.checkinDaysLocked(in.AccountID), in.DayKey)
	cur, longest := ledger.ComputeStreaks(days, today)
	m.checkins[key] = &api.CheckinRecord{
		AccountID: in.AccountID, UID: in.UID, DayKey: in.DayKey, MonthKey: in.DayKey[:7], Retroactive: true, StreakAfter: cur, ExpAwarded: m.cfg.CheckinBaseExp, CreatedAt: in.Now,
	}
	_, lvl, tot, _ := m.applyExpLocked(in.AccountID, in.UID, api.ExpActionCheckinRetro, m.cfg.CheckinBaseExp, in.DayKey, "", in.Now)
	a.CurrentStreak = cur
	a.LongestStreak = longest
	return api.RetroactiveCheckinOutcome{
		DayKey: in.DayKey, PaidWith: paidWith, CoinsSpent: coinsSpent, RetroactiveCards: a.RetroactiveCards,
		CurrentStreak: cur, LongestStreak: longest, ExpAwarded: m.cfg.CheckinBaseExp, TotalExp: tot, Level: lvl, CoinBalance: coinBal,
	}, nil
}

func (m *memStore) GetCheckinCalendar(_ context.Context, accountID string, month string, now int64) (api.CheckinCalendar, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if month == "" {
		month = ledger.UTCMonthString(now)
	}
	a := m.ensureAcct(accountID, 0)
	var recs []api.CheckinRecord
	for _, r := range m.checkins {
		if r.AccountID == accountID && r.MonthKey == month {
			recs = append(recs, *r)
		}
	}
	return api.CheckinCalendar{
		Month: month, Records: recs, CurrentStreak: a.CurrentStreak, LongestStreak: a.LongestStreak,
		RetroactiveCards: a.RetroactiveCards, CheckedInToday: a.LastCheckinDay == ledger.UTCDateString(now),
	}, nil
}

func (m *memStore) CreateTaskDef(_ context.Context, in api.CreateTaskDefInput) (api.TaskDef, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := in.TaskID
	if id == "" {
		id = m.nextID("task")
	}
	d := &api.TaskDef{
		TaskID: id, Kind: api.NormalizeSlug(in.Kind), Title: in.Title, Description: in.Description,
		ActionKey: api.NormalizeSlug(in.ActionKey), TargetCount: in.TargetCount, ExpReward: in.ExpReward, CoinReward: in.CoinReward,
		Active: in.Active, CreatedAt: in.Now, UpdatedAt: in.Now,
	}
	m.tasks[id] = d
	return *d, nil
}

func (m *memStore) UpdateTaskDef(_ context.Context, in api.UpdateTaskDefInput) (api.TaskDef, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.tasks[in.TaskID]
	if !ok {
		return api.TaskDef{}, api.ErrTaskNotFound
	}
	if in.Title != nil {
		d.Title = *in.Title
	}
	if in.Active != nil {
		d.Active = *in.Active
	}
	d.UpdatedAt = in.Now
	return *d, nil
}

func (m *memStore) DeleteTaskDef(_ context.Context, taskID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.tasks[taskID]; !ok {
		return api.ErrTaskNotFound
	}
	delete(m.tasks, taskID)
	return nil
}

func (m *memStore) ListTaskDefs(_ context.Context, kind string, activeOnly bool) ([]api.TaskDef, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.TaskDef
	for _, d := range m.tasks {
		if kind != "" && d.Kind != kind {
			continue
		}
		if activeOnly && !d.Active {
			continue
		}
		out = append(out, *d)
	}
	return out, nil
}

func (m *memStore) ListMyTasks(_ context.Context, accountID string, kind string, now int64) ([]api.TaskProgressView, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.TaskProgressView
	for _, d := range m.tasks {
		if !d.Active || (kind != "" && d.Kind != kind) {
			continue
		}
		period := api.TaskPeriodLifetime
		if d.Kind == api.TaskKindDaily {
			period = ledger.UTCDateString(now)
		}
		k := accountID + "|" + d.TaskID + "|" + period
		if v, ok := m.taskProgress[k]; ok {
			out = append(out, *v)
		} else {
			out = append(out, api.TaskProgressView{Task: *d, PeriodKey: period})
		}
	}
	return out, nil
}

func (m *memStore) RecordTaskProgress(_ context.Context, in api.RecordTaskProgressInput) ([]api.TaskProgressView, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delta := in.Delta
	if delta <= 0 {
		delta = 1
	}
	var out []api.TaskProgressView
	for _, d := range m.tasks {
		if !d.Active {
			continue
		}
		if in.TaskID != "" && d.TaskID != in.TaskID {
			continue
		}
		if in.TaskID == "" && d.ActionKey != api.NormalizeSlug(in.ActionKey) {
			continue
		}
		period := api.TaskPeriodLifetime
		if d.Kind == api.TaskKindDaily {
			period = ledger.UTCDateString(in.Now)
		}
		k := in.AccountID + "|" + d.TaskID + "|" + period
		v, ok := m.taskProgress[k]
		if !ok {
			v = &api.TaskProgressView{Task: *d, PeriodKey: period}
			m.taskProgress[k] = v
		}
		v.Progress = min(v.Progress+delta, d.TargetCount)
		if v.Progress >= d.TargetCount {
			v.Completed = true
			if v.CompletedAt == 0 {
				v.CompletedAt = in.Now
			}
		}
		out = append(out, *v)
	}
	return out, nil
}

func (m *memStore) ClaimTaskReward(_ context.Context, accountID string, uid int64, taskID string, now int64) (api.ClaimTaskOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.tasks[taskID]
	if !ok || !d.Active {
		return api.ClaimTaskOutcome{}, api.ErrTaskNotFound
	}
	period := api.TaskPeriodLifetime
	if d.Kind == api.TaskKindDaily {
		period = ledger.UTCDateString(now)
	}
	k := accountID + "|" + taskID + "|" + period
	v, ok := m.taskProgress[k]
	if !ok || !v.Completed {
		return api.ClaimTaskOutcome{}, api.ErrTaskNotCompleted
	}
	if v.Claimed {
		return api.ClaimTaskOutcome{}, api.ErrTaskAlreadyClaimed
	}
	v.Claimed = true
	v.ClaimedAt = now
	_, lvl, tot, _ := m.applyExpLocked(accountID, uid, api.ExpActionTaskReward, d.ExpReward, taskID+":"+period, "", now)
	var bal int64
	if d.CoinReward > 0 {
		cred, err := m.creditCoinLocked(api.CoinTransferInput{
			AccountID: accountID, Amount: d.CoinReward, Reason: api.CoinReasonTaskReward, RefKind: "task", RefID: taskID, IdempotencyKey: "task:" + k, Now: now,
		})
		if err != nil {
			return api.ClaimTaskOutcome{}, err
		}
		bal = cred.BalanceAfter
	}
	return api.ClaimTaskOutcome{TaskID: taskID, PeriodKey: period, ExpAwarded: d.ExpReward, CoinsAwarded: d.CoinReward, TotalExp: tot, Level: lvl, CoinBalance: bal}, nil
}

func (m *memStore) CreateFanclub(_ context.Context, in api.CreateFanclubInput) (api.Fanclub, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	name, ok := ledger.ValidateMedalName(in.MedalName)
	if !ok {
		return api.Fanclub{}, api.ErrInvalidMedalName
	}
	if _, exists := m.fanclubs[in.CreatorAccountID]; exists {
		return api.Fanclub{}, api.ErrFanclubAlreadyExists
	}
	fc := &api.Fanclub{CreatorAccountID: in.CreatorAccountID, CreatorUID: in.CreatorUID, MedalName: name, Description: in.Description, Active: true, CreatedAt: in.Now, UpdatedAt: in.Now}
	m.fanclubs[in.CreatorAccountID] = fc
	return *fc, nil
}

func (m *memStore) UpdateFanclub(_ context.Context, in api.UpdateFanclubInput) (api.Fanclub, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	fc, ok := m.fanclubs[in.CreatorAccountID]
	if !ok {
		return api.Fanclub{}, api.ErrFanclubNotFound
	}
	if in.MedalName != nil {
		name, okName := ledger.ValidateMedalName(*in.MedalName)
		if !okName {
			return api.Fanclub{}, api.ErrInvalidMedalName
		}
		fc.MedalName = name
	}
	if in.Active != nil {
		fc.Active = *in.Active
	}
	fc.UpdatedAt = in.Now
	return *fc, nil
}

func (m *memStore) GetFanclubByCreator(_ context.Context, creatorAccountID, viewerAccountID string, now int64) (api.Fanclub, *api.FanclubMember, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	fc, ok := m.fanclubs[creatorAccountID]
	if !ok {
		return api.Fanclub{}, nil, api.ErrFanclubNotFound
	}
	if viewerAccountID != "" {
		if mem, okMem := m.fanclubMems[creatorAccountID+"|"+viewerAccountID]; okMem {
			cp := *mem
			cp.MedalName = fc.MedalName
			return *fc, &cp, nil
		}
	}
	return *fc, nil, nil
}

func (m *memStore) JoinFanclub(_ context.Context, creatorAccountID, memberAccountID string, memberUID int64, now int64) (api.FanclubMember, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if creatorAccountID == memberAccountID {
		return api.FanclubMember{}, false, api.ErrCannotJoinOwnFanclub
	}
	fc, ok := m.fanclubs[creatorAccountID]
	if !ok {
		return api.FanclubMember{}, false, api.ErrFanclubNotFound
	}
	if !fc.Active {
		return api.FanclubMember{}, false, api.ErrFanclubInactive
	}
	k := creatorAccountID + "|" + memberAccountID
	if existing, exists := m.fanclubMems[k]; exists {
		return *existing, false, nil
	}
	hasEquipped := false
	for _, mem := range m.fanclubMems {
		if mem.MemberAccountID == memberAccountID && mem.Equipped {
			hasEquipped = true
		}
	}
	mem := &api.FanclubMember{
		CreatorAccountID: creatorAccountID, CreatorUID: fc.CreatorUID, MemberAccountID: memberAccountID, MemberUID: memberUID,
		MedalName: fc.MedalName, LastIntimacyDay: ledger.UTCDateString(now), Level: 1, Equipped: !hasEquipped, Active: true, JoinedAt: now, UpdatedAt: now,
	}
	m.fanclubMems[k] = mem
	fc.MemberCount++
	return *mem, true, nil
}

func (m *memStore) LeaveFanclub(_ context.Context, creatorAccountID, memberAccountID string, _ int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := creatorAccountID + "|" + memberAccountID
	if _, ok := m.fanclubMems[k]; !ok {
		return api.ErrNotFanclubMember
	}
	delete(m.fanclubMems, k)
	if fc, ok := m.fanclubs[creatorAccountID]; ok && fc.MemberCount > 0 {
		fc.MemberCount--
	}
	return nil
}

func (m *memStore) RecordIntimacy(_ context.Context, in api.RecordIntimacyInput) (api.RecordIntimacyOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	fc, ok := m.fanclubs[in.CreatorAccountID]
	if !ok {
		return api.RecordIntimacyOutcome{}, api.ErrFanclubNotFound
	}
	mem, ok := m.fanclubMems[in.CreatorAccountID+"|"+in.MemberAccountID]
	if !ok {
		return api.RecordIntimacyOutcome{}, api.ErrNotFanclubMember
	}
	today := ledger.UTCDateString(in.Now)
	base, prevLvl, decayed, _ := ledger.ApplyIntimacyDecay(mem.Intimacy, mem.LastIntimacyDay, mem.JoinedAt, today, m.cfg.FanclubInactivityDecayDays, m.cfg.FanclubDailyDecayAmount, m.cfg.FanclubMaxLevel)
	curDaily := mem.DailyIntimacy
	if mem.LastIntimacyDay != today {
		curDaily = 0
	}
	added, newDaily, rem, capped := ledger.ComputeDailyIntimacyGain(curDaily, in.Amount, m.cfg.FanclubDailyIntimacyCap)
	mem.Intimacy = base + added
	mem.DailyIntimacy = newDaily
	mem.LastIntimacyDay = today
	mem.Level = ledger.ComputeFanclubLevel(mem.Intimacy, m.cfg.FanclubMaxLevel)
	mem.Active = true
	return api.RecordIntimacyOutcome{
		CreatorAccountID: fc.CreatorAccountID, CreatorUID: fc.CreatorUID, MedalName: fc.MedalName,
		Intimacy: mem.Intimacy, Added: added, Decayed: decayed, DailyIntimacy: newDaily,
		DailyCap: m.cfg.FanclubDailyIntimacyCap, DailyRemaining: rem, Capped: capped,
		Level: mem.Level, PreviousLevel: prevLvl, LeveledUp: mem.Level > prevLvl,
	}, nil
}

func (m *memStore) ListMyFanclubs(_ context.Context, memberAccountID string, now int64) ([]api.FanclubMember, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	today := ledger.UTCDateString(now)
	var out []api.FanclubMember
	for _, mem := range m.fanclubMems {
		if mem.MemberAccountID != memberAccountID {
			continue
		}
		effInt, effLvl, _, active := ledger.ApplyIntimacyDecay(mem.Intimacy, mem.LastIntimacyDay, mem.JoinedAt, today, m.cfg.FanclubInactivityDecayDays, m.cfg.FanclubDailyDecayAmount, m.cfg.FanclubMaxLevel)
		cp := *mem
		if fc, ok := m.fanclubs[mem.CreatorAccountID]; ok {
			cp.MedalName = fc.MedalName
		}
		cp.Intimacy = effInt
		cp.Level = effLvl
		cp.Active = active
		out = append(out, cp)
	}
	return out, nil
}

func (m *memStore) EquipFanMedal(_ context.Context, memberAccountID, creatorAccountID string, _ int64) (api.FanclubMember, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	target, ok := m.fanclubMems[creatorAccountID+"|"+memberAccountID]
	if !ok {
		return api.FanclubMember{}, api.ErrNotFanclubMember
	}
	for _, mem := range m.fanclubMems {
		if mem.MemberAccountID == memberAccountID {
			mem.Equipped = false
		}
	}
	target.Equipped = true
	return *target, nil
}

func (m *memStore) BatchEquippedMedals(_ context.Context, accountIDs []string) (map[string]api.EquippedFanMedal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]api.EquippedFanMedal{}
	for _, id := range accountIDs {
		for _, mem := range m.fanclubMems {
			if mem.MemberAccountID == id && mem.Equipped {
				fc := m.fanclubs[mem.CreatorAccountID]
				if fc != nil && fc.Active {
					out[id] = api.EquippedFanMedal{
						AccountID: id, CreatorAccountID: fc.CreatorAccountID, CreatorUID: fc.CreatorUID,
						MedalName: fc.MedalName, Level: mem.Level, Intimacy: mem.Intimacy, Active: mem.Active,
					}
				}
			}
		}
	}
	return out, nil
}

func (m *memStore) GetOrGenerateAnnualReport(ctx context.Context, accountID string, uid int64, year int, now int64) (api.AnnualReport, error) {
	r, _, err := m.GenerateAnnualReportSnapshot(ctx, accountID, uid, year, now)
	return r, err
}

func (m *memStore) GenerateAnnualReportSnapshot(_ context.Context, accountID string, uid int64, year int, now int64) (api.AnnualReport, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := fmt.Sprintf("%s|%d", accountID, year)
	if existing, ok := m.annualReports[k]; ok {
		return existing, false, nil
	}
	a := m.ensureAcct(accountID, uid)
	var expEarned, coinsEarned, coinsSpent int64
	for _, e := range m.expLedger {
		if e.AccountID == accountID && e.Amount > 0 {
			expEarned += e.Amount
		}
	}
	for _, j := range m.coinJournal {
		if j.AccountID == accountID {
			if j.Direction == api.CoinDirectionCredit {
				coinsEarned += j.Amount
			} else {
				coinsSpent += j.Amount
			}
		}
	}
	var chkDays []string
	for _, c := range m.checkins {
		if c.AccountID == accountID && strings.HasPrefix(c.DayKey, fmt.Sprintf("%04d-", year)) {
			chkDays = append(chkDays, c.DayKey)
		}
	}
	_, longest := ledger.ComputeStreaks(chkDays, fmt.Sprintf("%04d-12-31", year))
	var fcJoined, quizzesPassed int
	for _, mem := range m.fanclubMems {
		if mem.MemberAccountID == accountID {
			fcJoined++
		}
	}
	for _, s := range m.sessions {
		if s.AccountID == accountID && s.Passed {
			quizzesPassed++
		}
	}
	tags, highlights := ledger.SynthesizeAnnualFootprint(a.Level, len(chkDays), longest, coinsEarned, coinsSpent, fcJoined, quizzesPassed, a.UnlockedPartitions)
	rep := api.AnnualReport{
		AccountID: accountID, UID: a.UID, Year: year, TotalExpEarned: expEarned, LevelReached: a.Level,
		CheckinDays: len(chkDays), LongestStreak: longest, CoinsEarned: coinsEarned, CoinsSpent: coinsSpent,
		FanclubsJoined: fcJoined, QuizzesPassed: quizzesPassed, TopTags: tags, Highlights: highlights, GeneratedAt: now,
	}
	m.annualReports[k] = rep
	return rep, true, nil
}

func (m *memStore) ListAnnualReportCandidateAccounts(_ context.Context, _ string, _ int) ([]struct {
	AccountID string
	UID       int64
}, error) {
	return nil, nil
}
func (m *memStore) ExportAccountData(context.Context, string) (api.ExportBundle, error) {
	return api.ExportBundle{}, nil
}
func (m *memStore) CleanupAccountData(context.Context, string) error { return nil }

func decodeErrCode(t *testing.T, body []byte) string {
	t.Helper()
	var env transport.ErrorEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("decode error envelope %q: %v", string(body), err)
	}
	if env.Error.Message == "" {
		t.Fatalf("expected localized error message in envelope: %+v", env)
	}
	return env.Error.Code
}

func TestGrowthHTTPAllSixItemsAndConcurrency(t *testing.T) {
	st := newMemStore()
	clk := &fakeClock{now: time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)}
	guard := &fakeGuard{principal: &access.Principal{AccountID: "user-1", UID: 1001}, allowAdmin: true}
	aud := &captureAudit{}
	jobQ := &fakeJobs{}
	accts := stubAccounts{
		1001: {AccountID: "user-1", UID: 1001},
		2001: {AccountID: "creator-1", UID: 2001},
		2002: {AccountID: "creator-2", UID: 2002},
	}

	routes := newMuxRoutes()
	h := Handlers{
		Store:     st,
		Accounts:  accts,
		Jobs:      jobQ,
		Guard:     guard,
		Responder: stubResponder{},
		Audit:     aud,
		Clock:     clk,
	}
	if err := h.Register(routes); err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if len(routes.routes) != 33 {
		t.Fatalf("expected 33 registered routes, got %d", len(routes.routes))
	}

	do := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		var req *http.Request
		if body != "" {
			req = httptest.NewRequest(method, path, strings.NewReader(body))
		} else {
			req = httptest.NewRequest(method, path, nil)
		}
		routes.mux.ServeHTTP(rec, req)
		return rec
	}

	// --- ITEM 1: EXP Daily Cap, LV0->LV3 Promotion, Ledger & Admin Adjust ---
	for i := range 3 {
		res, err := st.AwardExp(t.Context(), "user-1", api.ExpActionWatch, fmt.Sprintf("v-%d", i), clk.Now().UnixMilli())
		if err != nil {
			t.Fatal(err)
		}
		if i < 2 && res.Awarded != 5 {
			t.Fatalf("watch %d expected 5 EXP, got %+v", i, res)
		}
		if i == 2 && (!res.Capped || res.Awarded != 0) {
			t.Fatalf("watch 2 expected capped, got %+v", res)
		}
	}
	rec := do(http.MethodPost, "/api/v1/admin/users/1001/exp/adjust", `{"delta":1500,"reason":"contest winner"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"level":3`) {
		t.Fatalf("admin adjust EXP failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodGet, "/api/v1/me/growth", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"totalExp":1510`) {
		t.Fatalf("GET /me/growth failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodGet, "/api/v1/me/growth/exp-ledger", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"admin_adjust"`) {
		t.Fatalf("GET /me/growth/exp-ledger failed: %d %s", rec.Code, rec.Body.String())
	}

	// --- ITEM 2: Quiz Bank Admin CRUD, Random Session, Expiry, Anti-Replay & Promotion ---
	rec = do(http.MethodPost, "/api/v1/admin/quizzes/questions", `{"category":"formal_member","prompt":"What is DokiDoki?","options":["Community","Toaster"],"correctIndex":0,"difficulty":"easy"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create quiz question failed: %d %s", rec.Code, rec.Body.String())
	}
	var qEnv struct {
		Data AdminQuizQuestionData `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &qEnv); err != nil {
		t.Fatal(err)
	}
	qID := qEnv.Data.QuestionID

	rec = do(http.MethodGet, "/api/v1/admin/quizzes/questions?category=formal_member", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), qID) {
		t.Fatalf("admin list quiz questions failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodPatch, "/api/v1/admin/quizzes/questions/"+qID, `{"prompt":"Updated prompt?"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Updated prompt?") {
		t.Fatalf("admin update quiz question failed: %d %s", rec.Code, rec.Body.String())
	}

	// Start session and verify correctIndex is NEVER leaked.
	rec = do(http.MethodPost, "/api/v1/quizzes/sessions", `{"category":"formal_member"}`)
	if rec.Code != http.StatusCreated || strings.Contains(rec.Body.String(), "correctIndex") {
		t.Fatalf("create quiz session failed or leaked answer: %d %s", rec.Code, rec.Body.String())
	}
	var sEnv struct {
		Data QuizSessionData `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &sEnv); err != nil {
		t.Fatal(err)
	}
	sessID := sEnv.Data.SessionID

	// Submit passing answers -> promotes formal member & awards EXP.
	rec = do(http.MethodPost, "/api/v1/quizzes/sessions/"+sessID+"/submit", fmt.Sprintf(`{"answers":[{"questionId":%q,"selectedIndex":0}]}`, qID))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"promotedFormal":true`) {
		t.Fatalf("submit quiz failed: %d %s", rec.Code, rec.Body.String())
	}
	// Anti-replay: second submission MUST return 409 growth.quiz_already_submitted!
	rec = do(http.MethodPost, "/api/v1/quizzes/sessions/"+sessID+"/submit", fmt.Sprintf(`{"answers":[{"questionId":%q,"selectedIndex":0}]}`, qID))
	if rec.Code != http.StatusConflict || decodeErrCode(t, rec.Body.Bytes()) != "growth.quiz_already_submitted" {
		t.Fatalf("expected 409 quiz_already_submitted, got %d %s", rec.Code, rec.Body.String())
	}

	// Timer expiry check: create a session, advance clock past 30 min, submit -> 409 growth.quiz_session_expired!
	rec = do(http.MethodPost, "/api/v1/quizzes/sessions", `{"category":"formal_member"}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &sEnv); err != nil {
		t.Fatal(err)
	}
	expSessID := sEnv.Data.SessionID
	clk.Set(clk.Now().Add(45 * time.Minute))
	rec = do(http.MethodPost, "/api/v1/quizzes/sessions/"+expSessID+"/submit", `{"answers":[]}`)
	if rec.Code != http.StatusConflict || decodeErrCode(t, rec.Body.Bytes()) != "growth.quiz_session_expired" {
		t.Fatalf("expected 409 quiz_session_expired, got %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodGet, "/api/v1/me/quizzes/history", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), sessID) {
		t.Fatalf("GET /me/quizzes/history failed: %d %s", rec.Code, rec.Body.String())
	}
	// Delete extra question test.
	rec = do(http.MethodPost, "/api/v1/admin/quizzes/questions", `{"category":"anime","prompt":"Temp","options":["A","B"],"correctIndex":0}`)
	var tmpQ struct {
		Data AdminQuizQuestionData `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tmpQ)
	rec = do(http.MethodDelete, "/api/v1/admin/quizzes/questions/"+tmpQ.Data.QuestionID, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE quiz question failed: %d", rec.Code)
	}

	// --- ITEM 3: Daily Check-In, Streak, Retroactive Card Repair, Calendar & Tasks ---
	// Check-in Dec 5, skip Dec 6, check-in Dec 7 -> streak=1; repair Dec 6 -> streak=3!
	clk.Set(time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC))
	rec = do(http.MethodPost, "/api/v1/me/check-in", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"currentStreak":1`) {
		t.Fatalf("Dec 5 check-in failed: %d %s", rec.Code, rec.Body.String())
	}
	// Idempotent repeat same day.
	rec = do(http.MethodPost, "/api/v1/me/check-in", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"alreadyCheckedIn":true`) {
		t.Fatalf("repeat check-in must be idempotent: %d %s", rec.Code, rec.Body.String())
	}
	clk.Set(time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC))
	rec = do(http.MethodPost, "/api/v1/me/check-in", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"currentStreak":1`) {
		t.Fatalf("Dec 7 check-in failed: %d %s", rec.Code, rec.Body.String())
	}
	// Seed 20 coins and buy a retroactive card via /me/coins/spend, then repair Dec 6!
	if _, err := st.Credit(t.Context(), api.CoinTransferInput{
		AccountID: "user-1", Amount: 20, Reason: api.CoinReasonAdminGrant, IdempotencyKey: "seed-coins", Now: clk.Now().UnixMilli(),
	}); err != nil {
		t.Fatal(err)
	}
	rec = do(http.MethodPost, "/api/v1/me/coins/spend", `{"reason":"retroactive_card","idempotencyKey":"buy-card-http-1"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"retroactiveCards":1`) {
		t.Fatalf("spend for retroactive card failed: %d %s", rec.Code, rec.Body.String())
	}
	// Idempotent replay does NOT double-debit or double-grant cards.
	rec = do(http.MethodPost, "/api/v1/me/coins/spend", `{"reason":"retroactive_card","idempotencyKey":"buy-card-http-1"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"idempotent":true`) || !strings.Contains(rec.Body.String(), `"retroactiveCards":1`) {
		t.Fatalf("spend replay must be idempotent: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodPost, "/api/v1/me/check-in/retroactive", `{"dayKey":"2026-12-06","paymentMethod":"card"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"currentStreak":3`) || !strings.Contains(rec.Body.String(), `"paidWith":"card"`) {
		t.Fatalf("retroactive check-in repair failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodGet, "/api/v1/me/check-in/calendar?month=2026-12", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"2026-12-06"`) {
		t.Fatalf("GET check-in calendar failed: %d %s", rec.Code, rec.Body.String())
	}

	// Admin task CRUD + progress + atomic claim & anti-double-claim.
	rec = do(http.MethodPost, "/api/v1/admin/tasks", `{"kind":"daily","title":"Post 2 comments","actionKey":"comment","targetCount":2,"expReward":25,"coinReward":3}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create task failed: %d %s", rec.Code, rec.Body.String())
	}
	var tEnv struct {
		Data TaskDefData `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tEnv)
	taskID := tEnv.Data.TaskID

	rec = do(http.MethodGet, "/api/v1/admin/tasks", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), taskID) {
		t.Fatalf("admin list tasks failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodPatch, "/api/v1/admin/tasks/"+taskID, `{"title":"Post two comments"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin patch task failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodGet, "/api/v1/me/tasks?kind=daily", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), taskID) {
		t.Fatalf("list my tasks failed: %d %s", rec.Code, rec.Body.String())
	}
	// Claim before completion -> 409 task_not_completed.
	rec = do(http.MethodPost, "/api/v1/me/tasks/"+taskID+"/claim", "")
	if rec.Code != http.StatusConflict || decodeErrCode(t, rec.Body.Bytes()) != "growth.task_not_completed" {
		t.Fatalf("expected 409 task_not_completed, got %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodPost, "/api/v1/me/tasks/progress", `{"actionKey":"comment","delta":2}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"completed":true`) {
		t.Fatalf("record task progress failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodPost, "/api/v1/me/tasks/"+taskID+"/claim", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"expAwarded":25`) || !strings.Contains(rec.Body.String(), `"coinsAwarded":3`) {
		t.Fatalf("claim task failed: %d %s", rec.Code, rec.Body.String())
	}
	// Repeat claim -> 409 task_already_claimed.
	rec = do(http.MethodPost, "/api/v1/me/tasks/"+taskID+"/claim", "")
	if rec.Code != http.StatusConflict || decodeErrCode(t, rec.Body.Bytes()) != "growth.task_already_claimed" {
		t.Fatalf("expected 409 task_already_claimed, got %d %s", rec.Code, rec.Body.String())
	}
	// Admin delete task route check.
	rec = do(http.MethodPost, "/api/v1/admin/tasks", `{"kind":"novice","title":"Temp","actionKey":"login","targetCount":1,"expReward":5,"coinReward":0}`)
	var tmpT struct {
		Data TaskDefData `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tmpT)
	rec = do(http.MethodDelete, "/api/v1/admin/tasks/"+tmpT.Data.TaskID, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE task failed: %d", rec.Code)
	}

	// --- ITEM 4: Double-Entry Coin Ledger & Concurrent Overdraft Rejection ---
	if _, err := st.Credit(t.Context(), api.CoinTransferInput{
		AccountID: "overdraft-user", Amount: 10, Reason: api.CoinReasonAdminGrant, IdempotencyKey: "od-seed", Now: clk.Now().UnixMilli(),
	}); err != nil {
		t.Fatal(err)
	}
	var raceOK, raceDenied atomic.Int64
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, err := st.SpendCoins(t.Context(), api.SpendCoinsInput{
				AccountID: "overdraft-user", UID: 3001, Reason: api.CoinReasonBounty, Amount: 4,
				IdempotencyKey: fmt.Sprintf("od-k-%d", idx), Now: clk.Now().UnixMilli(),
			})
			switch {
			case err == nil:
				raceOK.Add(1)
			case errors.Is(err, api.ErrInsufficientCoins):
				raceDenied.Add(1)
			default:
				t.Errorf("unexpected race error: %v", err)
			}
		}(i)
	}
	wg.Wait()
	if raceOK.Load() != 2 || raceDenied.Load() != 6 {
		t.Fatalf("concurrent overdraft guard failed: ok=%d denied=%d", raceOK.Load(), raceDenied.Load())
	}
	odBal, _ := st.GetBalance(t.Context(), "overdraft-user")
	if odBal.Balance != 2 || odBal.TotalDebited != 8 {
		t.Fatalf("overdraft user balance broken: %+v", odBal)
	}
	rec = do(http.MethodGet, "/api/v1/me/coins/ledger", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"debitAccount"`) || !strings.Contains(rec.Body.String(), `"creditAccount"`) {
		t.Fatalf("GET /me/coins/ledger failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodGet, "/api/v1/me/coins/ledger?reason=vip_monthly_grant", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /me/coins/ledger?reason=vip_monthly_grant failed: %d %s", rec.Code, rec.Body.String())
	}

	// --- ITEM 5: Creator Fanclub, Daily Intimacy Cap, Decay, Equip & Hydration ---
	guard.setPrincipal(&access.Principal{AccountID: "creator-1", UID: 2001}, false)
	rec = do(http.MethodPost, "/api/v1/me/fanclub", `{"medalName":"A"}`)
	if rec.Code != http.StatusUnprocessableEntity || decodeErrCode(t, rec.Body.Bytes()) != "growth.invalid_medal_name" {
		t.Fatalf("expected 422 invalid_medal_name, got %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodPost, "/api/v1/me/fanclub", `{"medalName":"Star","description":"Starlight fans"}`)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"medalName":"Star"`) {
		t.Fatalf("create fanclub failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodPatch, "/api/v1/me/fanclub", `{"medalName":"Nova"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"medalName":"Nova"`) {
		t.Fatalf("update fanclub failed: %d %s", rec.Code, rec.Body.String())
	}
	// Second creator activates fanclub for equip switching test.
	guard.setPrincipal(&access.Principal{AccountID: "creator-2", UID: 2002}, false)
	rec = do(http.MethodPost, "/api/v1/me/fanclub", `{"medalName":"Luna"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("creator-2 fanclub failed: %d %s", rec.Code, rec.Body.String())
	}

	// Switch back to user-1 and join both fanclubs.
	guard.setPrincipal(&access.Principal{AccountID: "user-1", UID: 1001}, true)
	rec = do(http.MethodGet, "/api/v1/users/2001/fanclub", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"Nova"`) {
		t.Fatalf("GET user fanclub failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodPost, "/api/v1/fanclubs/2001/join", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"joined":true`) {
		t.Fatalf("join creator-1 fanclub failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodPost, "/api/v1/fanclubs/2002/join", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("join creator-2 fanclub failed: %d %s", rec.Code, rec.Body.String())
	}
	// Daily intimacy capped at 1500.
	rec = do(http.MethodPost, "/api/v1/fanclubs/2001/intimacy", `{"amount":2000,"source":"live"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"added":1500`) || !strings.Contains(rec.Body.String(), `"capped":true`) {
		t.Fatalf("record intimacy failed: %d %s", rec.Code, rec.Body.String())
	}
	// Equip creator-2's medal ("Luna"), verify via public level badge & BatchEquippedMedals!
	rec = do(http.MethodPut, "/api/v1/me/fanclubs/2002/equip", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"equipped":true`) {
		t.Fatalf("equip medal failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodGet, "/api/v1/users/1001/level", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"medalName":"Luna"`) {
		t.Fatalf("GET public level with equipped medal failed: %d %s", rec.Code, rec.Body.String())
	}
	// Advance clock 10 days -> list my fanclubs reflects live inactivity decay on creator-1 (1500 - 3*100 = 1200, active=false).
	clk.Set(clk.Now().AddDate(0, 0, 10))
	rec = do(http.MethodGet, "/api/v1/me/fanclubs", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"intimacy":1200`) || !strings.Contains(rec.Body.String(), `"active":false`) {
		t.Fatalf("expected decayed fanclub intimacy 1200 & active=false, got %d %s", rec.Code, rec.Body.String())
	}
	// Leave creator-2 fanclub.
	rec = do(http.MethodDelete, "/api/v1/fanclubs/2002/join", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("leave fanclub failed: %d", rec.Code)
	}

	// --- ITEM 6: Annual Community Footprint Snapshot & Heavy Batch Job Enqueue ---
	rec = do(http.MethodGet, "/api/v1/me/annual-reports/2026", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"checkinDays":3`) || !strings.Contains(rec.Body.String(), `"quizzesPassed":1`) {
		t.Fatalf("GET annual report failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodPost, "/api/v1/admin/annual-reports/2026/generate", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"queued"`) || len(jobQ.enqueued) != 1 || jobQ.enqueued[0].Queue != jobs.QueueHeavy {
		t.Fatalf("admin generate annual report failed: %d %s jobs=%+v", rec.Code, rec.Body.String(), jobQ.enqueued)
	}
	// Duplicate enqueue returns already_queued cleanly.
	rec = do(http.MethodPost, "/api/v1/admin/annual-reports/2026/generate", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"already_queued"`) {
		t.Fatalf("duplicate annual report enqueue failed: %d %s", rec.Code, rec.Body.String())
	}

	// Verify audit trail recorded all admin mutations.
	if len(aud.events) < 8 {
		t.Fatalf("expected >=8 audit events across admin actions, got %d: %+v", len(aud.events), aud.events)
	}

	// Verify 429 rate-limit response with Retry-After header.
	rlRoutes := newMuxRoutes()
	hRL := Handlers{Store: st, Guard: guard, Responder: stubResponder{}, Admission: denyAdmission{}, Clock: clk}
	if err := hRL.Register(rlRoutes); err != nil {
		t.Fatal(err)
	}
	rlRec := httptest.NewRecorder()
	rlRoutes.mux.ServeHTTP(rlRec, httptest.NewRequest(http.MethodPost, "/api/v1/me/check-in", nil))
	if rlRec.Code != http.StatusTooManyRequests || rlRec.Header().Get("Retry-After") == "" || decodeErrCode(t, rlRec.Body.Bytes()) != "growth.rate_limited" {
		t.Fatalf("expected 429 rate_limited, got %d %s", rlRec.Code, rlRec.Body.String())
	}
}
