package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/internal/domain"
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

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type fakeGuard struct {
	mu        sync.Mutex
	principal *access.Principal
	perms     map[string]bool
}

func (g *fakeGuard) setPrincipal(p *access.Principal, perms ...string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.principal = p
	g.perms = make(map[string]bool, len(perms))
	for _, perm := range perms {
		g.perms[perm] = true
	}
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

func (g *fakeGuard) RequirePermission(perm string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		p := g.principal
		allowed := g.perms[perm]
		g.mu.Unlock()
		if p == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !allowed {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next(w, r, *p)
	}
}

func (g *fakeGuard) RequireBearerOnly(perm string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		p := g.principal
		allowed := g.perms[perm]
		g.mu.Unlock()
		if p == nil || p.AuthMethod != access.AuthBearer {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !allowed {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next(w, r, *p)
	}
}

type testResponder struct{}

func (testResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

func (testResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	writeJSONEnvelope(w, http.StatusOK, data, meta...)
}

func (testResponder) Created(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	writeJSONEnvelope(w, http.StatusCreated, data, meta...)
}

func (testResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (testResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"code":    spec.Code,
			"message": spec.Message,
		},
	})
}

func writeJSONEnvelope(w http.ResponseWriter, status int, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	body := map[string]any{"data": data}
	if len(meta) > 0 && meta[0] != nil {
		body["meta"] = meta[0]
	}
	_ = json.NewEncoder(w).Encode(body)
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

type fakeCacheNamespace struct {
	mu    sync.Mutex
	items map[string]any
}

func (n *fakeCacheNamespace) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	n.mu.Lock()
	if v, ok := n.items[key]; ok {
		n.mu.Unlock()
		return v, nil
	}
	n.mu.Unlock()
	entry, err := load(ctx)
	if err != nil {
		return nil, err
	}
	if entry.TTL >= 0 {
		n.mu.Lock()
		n.items[key] = entry.Value
		n.mu.Unlock()
	}
	return entry.Value, nil
}

func (n *fakeCacheNamespace) Get(_ context.Context, key string) (any, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	v, ok := n.items[key]
	return v, ok
}

func (n *fakeCacheNamespace) Set(_ context.Context, key string, entry hotcache.Entry) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.items[key] = entry.Value
}

func (n *fakeCacheNamespace) Delete(key string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.items, key)
}

func (n *fakeCacheNamespace) Purge() {
	n.mu.Lock()
	defer n.mu.Unlock()
	clear(n.items)
}

type fakeCacheFactory struct {
	mu  sync.Mutex
	nss map[string]*fakeCacheNamespace
}

func newFakeCacheFactory() *fakeCacheFactory {
	return &fakeCacheFactory{nss: map[string]*fakeCacheNamespace{}}
}

func (f *fakeCacheFactory) Namespace(spec hotcache.Spec) (hotcache.Namespace, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ns := &fakeCacheNamespace{items: map[string]any{}}
	f.nss[spec.Name] = ns
	return ns, nil
}

type fakeRuntimeCfg struct {
	raw []byte
}

func (r *fakeRuntimeCfg) GetRaw(_ context.Context, _ string) ([]byte, int64, bool, error) {
	if len(r.raw) == 0 {
		return nil, 0, false, nil
	}
	return r.raw, 1, true, nil
}

type fakeWorkLookup struct {
	works map[string]content.WorkSummary
}

func (w *fakeWorkLookup) ResolveWork(_ context.Context, _, kind, id string) (content.WorkSummary, bool, error) {
	item, ok := w.works[kind+":"+id]
	return item, ok, nil
}

type fakeCoinCredit struct {
	AccountID      string
	Amount         int64
	Reason         string
	IdempotencyKey string
}

// memoryStore implements api.Store in memory for deterministic HTTP handler testing.
type memoryStore struct {
	mu                sync.Mutex
	seq               int64
	cfg               *fakeRuntimeCfg
	placementsLoads   atomic.Int32
	placements        map[string]api.Placement
	contests          map[string]api.Contest
	entries           map[string]api.ContestEntry
	rewards           map[string]api.ContestRewardRecord // key: contestID + ":" + entryID
	coinCredits       []fakeCoinCredit
	coinCreditedKeys  map[string]bool
	docs              map[string]api.EditorialDoc
	tickets           map[string]api.SupportTicket
	ticketMessages    map[string][]api.SupportTicketMessage
	healthSamples     []api.HealthSample
	incidents         map[string]api.StatusIncident
	pingLatencyMs     int64
	pingErr           error
}

func newMemoryStore(cfg *fakeRuntimeCfg) *memoryStore {
	return &memoryStore{
		cfg:              cfg,
		placements:       map[string]api.Placement{},
		contests:         map[string]api.Contest{},
		entries:          map[string]api.ContestEntry{},
		rewards:          map[string]api.ContestRewardRecord{},
		coinCreditedKeys: map[string]bool{},
		docs:             map[string]api.EditorialDoc{},
		tickets:          map[string]api.SupportTicket{},
		ticketMessages:   map[string][]api.SupportTicketMessage{},
		incidents:        map[string]api.StatusIncident{},
		pingLatencyMs:    18,
	}
}

func (m *memoryStore) nextID(prefix string) string {
	m.seq++
	return fmt.Sprintf("%s-%d", prefix, m.seq)
}

func (m *memoryStore) settings(ctx context.Context) config.Settings {
	return config.Load(ctx, m.cfg)
}

func (m *memoryStore) ListEnabledPlacements(_ context.Context) ([]api.Placement, error) {
	m.placementsLoads.Add(1)
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]api.Placement, 0, len(m.placements))
	for _, p := range m.placements {
		if p.Enabled {
			out = append(out, p)
		}
	}
	return out, nil
}

func (m *memoryStore) ListPlacementsAdmin(_ context.Context, q api.ListPlacementsQuery) ([]api.Placement, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.Placement
	for _, p := range m.placements {
		if q.Kind != "" && p.Kind != q.Kind {
			continue
		}
		if q.PartitionID != "" && p.PartitionID != q.PartitionID {
			continue
		}
		if q.Locale != "" && p.Locale != q.Locale {
			continue
		}
		if q.Enabled != nil && p.Enabled != *q.Enabled {
			continue
		}
		out = append(out, p)
	}
	return out, int64(len(out)), nil
}

func (m *memoryStore) CreatePlacement(_ context.Context, in api.Placement) (api.Placement, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !api.ValidPlacementKind(in.Kind) || strings.TrimSpace(in.Title) == "" {
		return api.Placement{}, api.ErrInvalidInput
	}
	in.ID = m.nextID("plc")
	in.CreatedAt = in.UpdatedAt
	m.placements[in.ID] = in
	return in, nil
}

func (m *memoryStore) UpdatePlacement(_ context.Context, id string, patch api.PlacementPatch) (api.Placement, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.placements[id]
	if !ok {
		return api.Placement{}, api.ErrPlacementNotFound
	}
	if patch.Title != nil {
		p.Title = *patch.Title
	}
	if patch.Priority != nil {
		p.Priority = *patch.Priority
	}
	if patch.Enabled != nil {
		p.Enabled = *patch.Enabled
	}
	if patch.StartAt != nil {
		p.StartAt = *patch.StartAt
	}
	if patch.EndAt != nil {
		p.EndAt = *patch.EndAt
	}
	p.UpdatedAt = patch.UpdatedAt
	p.UpdatedBy = patch.UpdatedBy
	m.placements[id] = p
	return p, nil
}

func (m *memoryStore) DeletePlacement(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.placements[id]; !ok {
		return api.ErrPlacementNotFound
	}
	delete(m.placements, id)
	return nil
}

func (m *memoryStore) ListContests(_ context.Context, q api.ListContestsQuery) ([]api.Contest, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.Contest
	for _, c := range m.contests {
		if q.Status != "" && c.Status != q.Status {
			continue
		}
		out = append(out, c)
	}
	return out, int64(len(out)), nil
}

func (m *memoryStore) GetContest(_ context.Context, contestID string) (api.Contest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.contests[contestID]; ok {
		return c, nil
	}
	for _, c := range m.contests {
		if c.Slug == contestID {
			return c, nil
		}
	}
	return api.Contest{}, api.ErrContestNotFound
}

func (m *memoryStore) CreateContest(_ context.Context, in api.Contest) (api.Contest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	in.Slug = api.NormalizeSlug(in.Slug)
	if !api.ValidSlug(in.Slug) || strings.TrimSpace(in.Title) == "" || !domain.ValidateRewardTiers(in.RewardTiers) {
		return api.Contest{}, api.ErrInvalidInput
	}
	for _, c := range m.contests {
		if c.Slug == in.Slug {
			return api.Contest{}, api.ErrContestSlugTaken
		}
	}
	if in.Status == "" {
		in.Status = api.ContestStatusDraft
	}
	in.ID = m.nextID("cnt")
	in.CreatedAt = in.UpdatedAt
	m.contests[in.ID] = in
	return in, nil
}

func (m *memoryStore) UpdateContest(_ context.Context, contestID string, patch api.ContestPatch) (api.Contest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.contests[contestID]
	if !ok {
		return api.Contest{}, api.ErrContestNotFound
	}
	if patch.Title != nil {
		c.Title = *patch.Title
	}
	if patch.Status != nil {
		c.Status = *patch.Status
	}
	if patch.JudgeWeightPercent != nil {
		c.JudgeWeightPercent = *patch.JudgeWeightPercent
	}
	if patch.TagNamesSet {
		c.TagNames = patch.TagNames
	}
	if patch.RewardTiersSet {
		c.RewardTiers = patch.RewardTiers
	}
	c.UpdatedAt = patch.UpdatedAt
	m.contests[contestID] = c
	return c, nil
}

func (m *memoryStore) ListContestEntries(_ context.Context, q api.ListContestEntriesQuery) ([]api.ContestEntry, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.contests[q.ContestID]
	if !ok {
		return nil, 0, api.ErrContestNotFound
	}
	var list []api.ContestEntry
	for _, e := range m.entries {
		if e.ContestID == c.ID {
			list = append(list, e)
		}
	}
	ranked := domain.RankContestEntries(list, c.JudgeWeightPercent)
	return ranked, int64(len(ranked)), nil
}

func (m *memoryStore) SubmitContestEntry(ctx context.Context, in api.SubmitContestEntryInput) (api.ContestEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.contests[in.ContestID]
	if !ok {
		return api.ContestEntry{}, api.ErrContestNotFound
	}
	if c.Status != api.ContestStatusOpen {
		return api.ContestEntry{}, api.ErrContestNotOpen
	}
	cfg := m.settings(ctx)
	userCount := 0
	for _, e := range m.entries {
		if e.ContestID == c.ID && e.WorkType == in.WorkType && e.WorkRef == in.WorkRef {
			return api.ContestEntry{}, api.ErrContestEntryExists
		}
		if e.ContestID == c.ID && e.AuthorAccountID == in.AuthorAccountID {
			userCount++
		}
	}
	if userCount >= cfg.ContestMaxEntriesPerUser {
		return api.ContestEntry{}, api.ErrContestEntryLimit
	}
	entry := api.ContestEntry{
		ID:               m.nextID("ent"),
		ContestID:        c.ID,
		WorkType:         in.WorkType,
		WorkRef:          in.WorkRef,
		WorkTitle:        in.WorkTitle,
		MatchedTags:      in.MatchedTags,
		AuthorAccountID:  in.AuthorAccountID,
		AuthorUID:        in.AuthorUID,
		EnrollmentSource: in.EnrollmentSource,
		PopularityScore:  in.PopularityScore,
		FinalScore:       domain.ComputeFinalScore(in.PopularityScore, 0, c.JudgeWeightPercent),
		RewardStatus:     api.RewardStatusPending,
		SubmittedAt:      in.Now,
		UpdatedAt:        in.Now,
	}
	m.entries[entry.ID] = entry
	c.EntryCount++
	m.contests[c.ID] = c
	return entry, nil
}

func (m *memoryStore) SyncContestEntries(_ context.Context, in api.SyncContestEntriesInput) (api.SyncContestEntriesResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.contests[in.ContestID]
	if !ok {
		return api.SyncContestEntriesResult{}, api.ErrContestNotFound
	}
	res := api.SyncContestEntriesResult{ContestID: c.ID}
	for _, cand := range in.Candidates {
		matched := domain.MatchContestTags(c.TagNames, cand.Tags)
		if in.RequireTagMatch && len(c.TagNames) > 0 && len(matched) == 0 {
			res.Skipped++
			continue
		}
		var dupID string
		for id, e := range m.entries {
			if e.ContestID == c.ID && e.WorkType == cand.WorkType && e.WorkRef == cand.WorkRef {
				dupID = id
				break
			}
		}
		if dupID != "" {
			if in.UpdatePopularity {
				e := m.entries[dupID]
				e.PopularityScore = cand.PopularityScore
				e.FinalScore = domain.ComputeFinalScore(e.PopularityScore, e.JudgeScore, c.JudgeWeightPercent)
				e.UpdatedAt = in.Now
				m.entries[dupID] = e
				res.Updated++
				res.Entries = append(res.Entries, e)
			} else {
				res.Skipped++
			}
			continue
		}
		e := api.ContestEntry{
			ID:               m.nextID("ent"),
			ContestID:        c.ID,
			WorkType:         cand.WorkType,
			WorkRef:          cand.WorkRef,
			WorkTitle:        cand.WorkTitle,
			MatchedTags:      matched,
			AuthorAccountID:  cand.AuthorAccountID,
			AuthorUID:        cand.AuthorUID,
			EnrollmentSource: api.EnrollmentSourceTagSync,
			PopularityScore:  cand.PopularityScore,
			FinalScore:       domain.ComputeFinalScore(cand.PopularityScore, 0, c.JudgeWeightPercent),
			RewardStatus:     api.RewardStatusPending,
			SubmittedAt:      in.Now,
			UpdatedAt:        in.Now,
		}
		m.entries[e.ID] = e
		c.EntryCount++
		res.Enrolled++
		res.Entries = append(res.Entries, e)
	}
	m.contests[c.ID] = c
	return res, nil
}

func (m *memoryStore) ScoreContestEntry(_ context.Context, in api.ScoreContestEntryInput) (api.ContestEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.contests[in.ContestID]
	if !ok {
		return api.ContestEntry{}, api.ErrContestNotFound
	}
	e, ok := m.entries[in.EntryID]
	if !ok || e.ContestID != c.ID {
		return api.ContestEntry{}, api.ErrContestEntryNotFound
	}
	if in.PopularityScore != nil {
		e.PopularityScore = *in.PopularityScore
	}
	e.JudgeScore = in.JudgeScore
	e.FinalScore = domain.ComputeFinalScore(e.PopularityScore, e.JudgeScore, c.JudgeWeightPercent)
	e.ScoredBy = in.JudgeAccountID
	e.ScoredAt = in.Now
	e.UpdatedAt = in.Now
	m.entries[e.ID] = e
	return e, nil
}

func (m *memoryStore) SettleContest(_ context.Context, contestID, adminAccountID string, now int64) (api.SettleContestOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.contests[contestID]
	if !ok {
		return api.SettleContestOutcome{}, api.ErrContestNotFound
	}
	if c.Status != api.ContestStatusOpen && c.Status != api.ContestStatusJudging && c.Status != api.ContestStatusSettled {
		return api.SettleContestOutcome{}, api.ErrContestInvalidStatus
	}
	var list []api.ContestEntry
	for _, e := range m.entries {
		if e.ContestID == c.ID {
			list = append(list, e)
		}
	}
	ranked := domain.RankContestEntries(list, c.JudgeWeightPercent)
	outcome := api.SettleContestOutcome{
		ContestID:   c.ID,
		Status:      api.ContestStatusSettled,
		RankedCount: len(ranked),
		SettledAt:   now,
	}
	if c.SettledAt > 0 {
		outcome.SettledAt = c.SettledAt
	}
	for _, entry := range ranked {
		tier, hasTier := domain.MatchRewardTier(c.RewardTiers, entry.Rank)
		if hasTier {
			entry.RewardStatus = api.RewardStatusIssued
		}
		m.entries[entry.ID] = entry
		if !hasTier {
			continue
		}
		key := c.ID + ":" + entry.ID
		if existing, exists := m.rewards[key]; exists {
			outcome.AlreadyIssued++
			outcome.TotalCoinsIssued += existing.Coins
			outcome.Rewards = append(outcome.Rewards, existing)
			continue
		}
		idemKey := "contest_reward:" + c.ID + ":" + entry.ID
		creditStatus := api.CreditStatusNotApplicable
		var txID string
		if tier.Coins > 0 {
			if !m.coinCreditedKeys[idemKey] {
				m.coinCreditedKeys[idemKey] = true
				m.coinCredits = append(m.coinCredits, fakeCoinCredit{
					AccountID:      entry.AuthorAccountID,
					Amount:         tier.Coins,
					Reason:         api.CoinReasonContestReward,
					IdempotencyKey: idemKey,
				})
			}
			creditStatus = api.CreditStatusCredited
			txID = "tx-" + entry.ID
		}
		rec := api.ContestRewardRecord{
			ID:           m.nextID("rwd"),
			ContestID:    c.ID,
			EntryID:      entry.ID,
			AccountID:    entry.AuthorAccountID,
			UID:          entry.AuthorUID,
			Rank:         entry.Rank,
			TierTitle:    tier.Title,
			Coins:        tier.Coins,
			BadgeCode:    tier.BadgeCode,
			CoinTxID:     txID,
			CreditStatus: creditStatus,
			IssuedAt:     now,
			IssuedBy:     adminAccountID,
		}
		m.rewards[key] = rec
		outcome.NewlyIssued++
		outcome.TotalCoinsIssued += rec.Coins
		outcome.Rewards = append(outcome.Rewards, rec)
	}
	c.Status = api.ContestStatusSettled
	c.SettledAt = outcome.SettledAt
	m.contests[c.ID] = c
	return outcome, nil
}

func (m *memoryStore) ListContestRewards(_ context.Context, contestID string) ([]api.ContestRewardRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.contests[contestID]; !ok {
		return nil, api.ErrContestNotFound
	}
	var out []api.ContestRewardRecord
	for _, r := range m.rewards {
		if r.ContestID == contestID {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b api.ContestRewardRecord) int { return a.Rank - b.Rank })
	return out, nil
}

func (m *memoryStore) ListEditorialDocs(_ context.Context, q api.ListEditorialDocsQuery) ([]api.EditorialDoc, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.EditorialDoc
	for _, d := range m.docs {
		if q.DocType != "" && d.DocType != q.DocType {
			continue
		}
		if q.Category != "" && d.Category != q.Category {
			continue
		}
		if q.PublishedOnly && !d.Published {
			continue
		}
		if !q.PublishedOnly && q.Published != nil && d.Published != *q.Published {
			continue
		}
		if q.Locale != "" {
			if q.PublishedOnly && d.Locale != "" && d.Locale != q.Locale {
				continue
			}
			if !q.PublishedOnly && d.Locale != q.Locale {
				continue
			}
		}
		if q.Query != "" {
			needle := strings.ToLower(q.Query)
			if !strings.Contains(strings.ToLower(d.Title), needle) &&
				!strings.Contains(strings.ToLower(d.Summary), needle) &&
				!strings.Contains(strings.ToLower(d.BodyMarkdown), needle) {
				continue
			}
		}
		out = append(out, d)
	}
	return out, int64(len(out)), nil
}

func (m *memoryStore) GetEditorialDocByID(_ context.Context, docID, docType string, publishedOnly bool) (api.EditorialDoc, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.docs[docID]
	if !ok || (docType != "" && d.DocType != docType) || (publishedOnly && !d.Published) {
		return api.EditorialDoc{}, api.ErrDocNotFound
	}
	return d, nil
}

func (m *memoryStore) GetEditorialDocBySlug(_ context.Context, docType, slug, locale string, publishedOnly bool) (api.EditorialDoc, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var fallback *api.EditorialDoc
	for _, d := range m.docs {
		if d.DocType != docType || d.Slug != slug || (publishedOnly && !d.Published) {
			continue
		}
		if d.Locale == locale {
			return d, nil
		}
		if d.Locale == "" {
			cp := d
			fallback = &cp
		}
	}
	if fallback != nil {
		return *fallback, nil
	}
	return api.EditorialDoc{}, api.ErrDocNotFound
}

func (m *memoryStore) CreateEditorialDoc(_ context.Context, in api.EditorialDoc) (api.EditorialDoc, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !api.ValidDocType(in.DocType) || strings.TrimSpace(in.Title) == "" || strings.TrimSpace(in.BodyMarkdown) == "" {
		return api.EditorialDoc{}, api.ErrInvalidInput
	}
	if in.Slug != "" {
		for _, d := range m.docs {
			if d.DocType == in.DocType && d.Slug == in.Slug && d.Locale == in.Locale {
				return api.EditorialDoc{}, api.ErrDocSlugTaken
			}
		}
	}
	in.ID = m.nextID("doc")
	if in.Published && in.PublishedAt == 0 {
		in.PublishedAt = in.UpdatedAt
	}
	m.docs[in.ID] = in
	return in, nil
}

func (m *memoryStore) UpdateEditorialDoc(_ context.Context, docID string, patch api.EditorialDocPatch) (api.EditorialDoc, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.docs[docID]
	if !ok {
		return api.EditorialDoc{}, api.ErrDocNotFound
	}
	if patch.Title != nil {
		d.Title = *patch.Title
	}
	if patch.Published != nil {
		d.Published = *patch.Published
	}
	if d.Published && d.PublishedAt == 0 {
		d.PublishedAt = patch.UpdatedAt
	}
	d.UpdatedAt = patch.UpdatedAt
	m.docs[docID] = d
	return d, nil
}

func (m *memoryStore) DeleteEditorialDoc(_ context.Context, docID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.docs[docID]; !ok {
		return api.ErrDocNotFound
	}
	delete(m.docs, docID)
	return nil
}

func (m *memoryStore) CreateSupportTicket(ctx context.Context, in api.CreateSupportTicketInput) (api.SupportTicket, api.SupportTicketMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !api.ValidTicketCategory(in.Category) || strings.TrimSpace(in.Subject) == "" || strings.TrimSpace(in.Body) == "" {
		return api.SupportTicket{}, api.SupportTicketMessage{}, api.ErrInvalidInput
	}
	cfg := m.settings(ctx)
	count := 0
	for _, t := range m.tickets {
		if t.AccountID == in.AccountID {
			count++
		}
	}
	if count >= cfg.MaxSupportTicketsPerDay {
		return api.SupportTicket{}, api.SupportTicketMessage{}, api.ErrSupportDailyLimit
	}
	priority := in.Priority
	if priority == "" {
		priority = api.TicketPriorityNormal
	}
	t := api.SupportTicket{
		ID:           m.nextID("tkt"),
		AccountID:    in.AccountID,
		UID:          in.UID,
		Category:     in.Category,
		Subject:      in.Subject,
		Status:       api.TicketStatusOpen,
		Priority:     priority,
		MessageCount: 1,
		LastReplyAt:  in.Now,
		CreatedAt:    in.Now,
		UpdatedAt:    in.Now,
	}
	msg := api.SupportTicketMessage{
		ID:              m.nextID("msg"),
		TicketID:        t.ID,
		AuthorAccountID: in.AccountID,
		AuthorUID:       in.UID,
		AuthorRole:      api.TicketAuthorUser,
		Body:            in.Body,
		InternalNote:    false,
		CreatedAt:       in.Now,
	}
	m.tickets[t.ID] = t
	m.ticketMessages[t.ID] = []api.SupportTicketMessage{msg}
	return t, msg, nil
}

func (m *memoryStore) ListSupportTickets(_ context.Context, q api.ListSupportTicketsQuery) ([]api.SupportTicket, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.SupportTicket
	for _, t := range m.tickets {
		if q.AccountID != "" && t.AccountID != q.AccountID {
			continue
		}
		if q.Status != "" && t.Status != q.Status {
			continue
		}
		if q.Category != "" && t.Category != q.Category {
			continue
		}
		if q.Priority != "" && t.Priority != q.Priority {
			continue
		}
		if q.Assignee != "" && t.Assignee != q.Assignee {
			continue
		}
		out = append(out, t)
	}
	return out, int64(len(out)), nil
}

func (m *memoryStore) GetSupportTicket(_ context.Context, ticketID string, includeInternal bool) (api.SupportTicket, []api.SupportTicketMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tickets[ticketID]
	if !ok {
		return api.SupportTicket{}, nil, api.ErrTicketNotFound
	}
	var out []api.SupportTicketMessage
	for _, msg := range m.ticketMessages[ticketID] {
		if !includeInternal && msg.InternalNote {
			continue
		}
		out = append(out, msg)
	}
	return t, out, nil
}

func (m *memoryStore) UpdateSupportTicket(_ context.Context, ticketID string, patch api.UpdateSupportTicketPatch) (api.SupportTicket, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tickets[ticketID]
	if !ok {
		return api.SupportTicket{}, api.ErrTicketNotFound
	}
	if patch.Assignee != nil {
		t.Assignee = *patch.Assignee
	}
	if patch.Status != nil {
		if !api.ValidTicketStatus(*patch.Status) {
			return api.SupportTicket{}, api.ErrInvalidInput
		}
		t.Status = *patch.Status
	}
	if patch.Priority != nil {
		if !api.ValidTicketPriority(*patch.Priority) {
			return api.SupportTicket{}, api.ErrInvalidInput
		}
		t.Priority = *patch.Priority
	}
	t.UpdatedAt = patch.UpdatedAt
	if t.Status == api.TicketStatusClosed {
		t.ClosedAt = patch.UpdatedAt
	} else {
		t.ClosedAt = 0
	}
	m.tickets[ticketID] = t
	return t, nil
}

func (m *memoryStore) AddSupportTicketMessage(_ context.Context, in api.AddTicketMessageInput) (api.SupportTicket, api.SupportTicketMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tickets[in.TicketID]
	if !ok {
		return api.SupportTicket{}, api.SupportTicketMessage{}, api.ErrTicketNotFound
	}
	if in.AuthorRole == api.TicketAuthorUser {
		if t.AccountID != in.AuthorAccountID {
			return api.SupportTicket{}, api.SupportTicketMessage{}, api.ErrTicketForbidden
		}
		if t.Status == api.TicketStatusClosed {
			return api.SupportTicket{}, api.SupportTicketMessage{}, api.ErrTicketClosed
		}
	}
	msg := api.SupportTicketMessage{
		ID:              m.nextID("msg"),
		TicketID:        t.ID,
		AuthorAccountID: in.AuthorAccountID,
		AuthorUID:       in.AuthorUID,
		AuthorRole:      in.AuthorRole,
		Body:            in.Body,
		InternalNote:    in.AuthorRole == api.TicketAuthorStaff && in.InternalNote,
		CreatedAt:       in.Now,
	}
	if in.AuthorRole == api.TicketAuthorUser && t.Status == api.TicketStatusWaitingUser {
		t.Status = api.TicketStatusOpen
	} else if in.AuthorRole == api.TicketAuthorStaff && in.NewStatus != nil {
		t.Status = *in.NewStatus
	}
	t.MessageCount++
	t.LastReplyAt = in.Now
	t.UpdatedAt = in.Now
	m.tickets[t.ID] = t
	m.ticketMessages[t.ID] = append(m.ticketMessages[t.ID], msg)
	return t, msg, nil
}

func (m *memoryStore) PingDatabase(_ context.Context) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pingLatencyMs, m.pingErr
}

func (m *memoryStore) RecordHealthSamples(_ context.Context, samples []api.HealthSample) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range samples {
		if s.ID == "" {
			s.ID = m.nextID("smp")
		}
		m.healthSamples = append(m.healthSamples, s)
	}
	return nil
}

func (m *memoryStore) LatestSampleTimestamp(_ context.Context, component string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var latest int64
	for _, s := range m.healthSamples {
		if s.Component == component && s.SampledAt > latest {
			latest = s.SampledAt
		}
	}
	return latest, nil
}

func (m *memoryStore) ListHealthSamplesSince(_ context.Context, sinceMs int64) ([]api.HealthSample, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.HealthSample
	for _, s := range m.healthSamples {
		if s.SampledAt >= sinceMs {
			out = append(out, s)
		}
	}
	return out, nil
}

func (m *memoryStore) ListIncidents(_ context.Context, q api.ListIncidentsQuery) ([]api.StatusIncident, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.StatusIncident
	for _, inc := range m.incidents {
		if q.ActiveOnly && inc.Status == api.IncidentStatusResolved {
			continue
		}
		if !q.ActiveOnly && q.Status != "" && inc.Status != q.Status {
			continue
		}
		out = append(out, inc)
	}
	return out, int64(len(out)), nil
}

func (m *memoryStore) CreateIncident(_ context.Context, in api.CreateIncidentInput) (api.StatusIncident, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if strings.TrimSpace(in.Title) == "" || !api.ValidIncidentSeverity(in.Severity) || len(in.AffectedComponents) == 0 {
		return api.StatusIncident{}, api.ErrInvalidInput
	}
	status := in.Status
	if status == "" {
		status = api.IncidentStatusInvestigating
	}
	startedAt := in.StartedAt
	if startedAt == 0 {
		startedAt = in.Now
	}
	inc := api.StatusIncident{
		ID:                 m.nextID("inc"),
		Title:              in.Title,
		Severity:           in.Severity,
		Status:             status,
		AffectedComponents: in.AffectedComponents,
		StartedAt:          startedAt,
		CreatedAt:          in.Now,
		UpdatedAt:          in.Now,
	}
	if in.Message != "" {
		inc.Updates = append(inc.Updates, api.IncidentUpdate{
			ID:        m.nextID("iup"),
			Status:    status,
			Message:   in.Message,
			CreatedAt: in.Now,
			Author:    in.Author,
		})
	}
	m.incidents[inc.ID] = inc
	return inc, nil
}

func (m *memoryStore) AddIncidentUpdate(_ context.Context, in api.AddIncidentUpdateInput) (api.StatusIncident, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inc, ok := m.incidents[in.IncidentID]
	if !ok {
		return api.StatusIncident{}, api.ErrIncidentNotFound
	}
	if !api.ValidIncidentStatus(in.Status) || strings.TrimSpace(in.Message) == "" {
		return api.StatusIncident{}, api.ErrInvalidInput
	}
	inc.Updates = append(inc.Updates, api.IncidentUpdate{
		ID:        m.nextID("iup"),
		Status:    in.Status,
		Message:   in.Message,
		CreatedAt: in.Now,
		Author:    in.Author,
	})
	inc.Status = in.Status
	inc.UpdatedAt = in.Now
	if in.Status == api.IncidentStatusResolved {
		inc.ResolvedAt = in.Now
	}
	m.incidents[inc.ID] = inc
	return inc, nil
}

func (m *memoryStore) UpdateIncident(_ context.Context, incidentID string, patch api.UpdateIncidentPatch) (api.StatusIncident, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inc, ok := m.incidents[incidentID]
	if !ok {
		return api.StatusIncident{}, api.ErrIncidentNotFound
	}
	if patch.Title != nil {
		inc.Title = *patch.Title
	}
	if patch.Severity != nil {
		inc.Severity = *patch.Severity
	}
	if patch.Status != nil {
		inc.Status = *patch.Status
	}
	if patch.ComponentsSet {
		inc.AffectedComponents = patch.AffectedComponents
	}
	inc.UpdatedAt = patch.UpdatedAt
	m.incidents[inc.ID] = inc
	return inc, nil
}

func (m *memoryStore) ExportAccountData(_ context.Context, _ string) (api.ExportBundle, error) {
	return api.ExportBundle{}, nil
}

func (m *memoryStore) CleanupAccountData(_ context.Context, _ string) error {
	return nil
}

type testEnv struct {
	mux   *http.ServeMux
	store *memoryStore
	guard *fakeGuard
	clock *fakeClock
	audit *fakeAudit
	cache *fakeCacheFactory
	cfg   *fakeRuntimeCfg
	works *fakeWorkLookup
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	cfg := &fakeRuntimeCfg{raw: []byte(`{"placementsCacheTTLSeconds":60,"maxActivePopups":2,"maxSupportTicketsPerDay":2,"statusDegradedLatencyMs":200,"contestMaxEntriesPerUser":2}`)}
	st := newMemoryStore(cfg)
	clk := &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
	guard := &fakeGuard{}
	aud := &fakeAudit{}
	cache := newFakeCacheFactory()
	works := &fakeWorkLookup{works: map[string]content.WorkSummary{
		"video:v-1": {Kind: "video", ID: "v-1", Title: "Summer AMV", AuthorAccountID: "user-1"},
		"video:v-2": {Kind: "video", ID: "v-2", Title: "Winter AMV", AuthorAccountID: "user-1"},
		"video:v-3": {Kind: "video", ID: "v-3", Title: "Third AMV", AuthorAccountID: "user-1"},
		"video:v-9": {Kind: "video", ID: "v-9", Title: "Other User Work", AuthorAccountID: "user-2"},
	}}
	routes := newMuxRoutes()
	h := Handlers{
		Store:      st,
		RuntimeCfg: cfg,
		HotCache:   cache,
		Works:      works,
		Guard:      guard,
		Responder:  testResponder{},
		Audit:      aud,
		Clock:      clk,
	}
	if err := h.Register(routes); err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	return &testEnv{
		mux:   routes.mux,
		store: st,
		guard: guard,
		clock: clk,
		audit: aud,
		cache: cache,
		cfg:   cfg,
		works: works,
	}
}

func (e *testEnv) do(t *testing.T, method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rr := httptest.NewRecorder()
	e.mux.ServeHTTP(rr, req)
	return rr
}

func TestPlacementsScheduleWindowHotCacheAndStrongETag304(t *testing.T) {
	env := newTestEnv(t)
	nowMs := env.clock.Now().UnixMilli()
	admin := &access.Principal{AccountID: "admin-1", UID: 1}
	env.guard.setPrincipal(admin, permOperationsManage)

	// Create 1 active banner, 1 future banner, 1 expiring banner, and 3 popups (maxActivePopups=2).
	create := func(payload map[string]any) string {
		rr := env.do(t, http.MethodPost, "/api/v1/admin/site/placements", payload, nil)
		if rr.Code != http.StatusCreated {
			t.Fatalf("create placement status=%d body=%s", rr.Code, rr.Body.String())
		}
		var envResp struct{ Data PlacementData }
		if err := json.Unmarshal(rr.Body.Bytes(), &envResp); err != nil {
			t.Fatal(err)
		}
		return envResp.Data.ID
	}

	b1 := create(map[string]any{
		"kind": "banner", "title": "Main Banner", "priority": 100, "locale": "",
		"startAt": nowMs - 1000, "endAt": nowMs + 60_000,
	})
	_ = create(map[string]any{
		"kind": "banner", "title": "Future Banner", "priority": 200,
		"startAt": nowMs + 10_000, "endAt": nowMs + 100_000,
	})
	_ = create(map[string]any{
		"kind": "partition_featured", "partitionId": "anime", "title": "Anime Pick", "priority": 50,
	})
	for i := range 3 {
		create(map[string]any{
			"kind": "popup_notice", "title": fmt.Sprintf("Popup %d", i), "priority": 10 + i,
			"dismissible": true, "frequencyCapHours": 24,
		})
	}

	// Public GET hits store once, returns strong ETag (no W/) and Cache-Control.
	env.guard.setPrincipal(nil)
	rr1 := env.do(t, http.MethodGet, "/api/v1/site/placements?kind=banner", nil, nil)
	if rr1.Code != http.StatusOK {
		t.Fatalf("GET placements status=%d body=%s", rr1.Code, rr1.Body.String())
	}
	etag := rr1.Header().Get("ETag")
	if etag == "" || strings.HasPrefix(etag, "W/") {
		t.Fatalf("expected strong ETag without W/ prefix, got %q", etag)
	}
	if !strings.Contains(rr1.Header().Get("Cache-Control"), "max-age=60") {
		t.Fatalf("unexpected Cache-Control: %q", rr1.Header().Get("Cache-Control"))
	}
	var listResp struct{ Data []PlacementData }
	if err := json.Unmarshal(rr1.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Data) != 1 || listResp.Data[0].ID != b1 {
		t.Fatalf("expected only active banner %s, got %+v", b1, listResp.Data)
	}
	if gotLoads := env.store.placementsLoads.Load(); gotLoads != 1 {
		t.Fatalf("expected 1 store load, got %d", gotLoads)
	}

	// Second request with matching strong If-None-Match returns 304 and hits hotcache (store load stays 1!).
	rr304 := env.do(t, http.MethodGet, "/api/v1/site/placements?kind=banner", nil, map[string]string{"If-None-Match": etag})
	if rr304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified, got %d", rr304.Code)
	}
	if gotLoads := env.store.placementsLoads.Load(); gotLoads != 1 {
		t.Fatalf("expected hotcache hit keeping store loads=1, got %d", gotLoads)
	}

	// Popups respect maxActivePopups=2 cap.
	rrPopups := env.do(t, http.MethodGet, "/api/v1/site/placements?kind=popup_notice", nil, nil)
	var popupResp struct{ Data []PlacementData }
	_ = json.Unmarshal(rrPopups.Body.Bytes(), &popupResp)
	if len(popupResp.Data) != 2 {
		t.Fatalf("expected maxActivePopups=2 popups, got %d", len(popupResp.Data))
	}

	// Advancing clock past endAt expires b1 even while cached and invalidates ETag!
	env.clock.Advance(2 * time.Minute)
	rrExpired := env.do(t, http.MethodGet, "/api/v1/site/placements?kind=banner", nil, map[string]string{"If-None-Match": etag})
	if rrExpired.Code != http.StatusOK {
		t.Fatalf("expected 200 after expiry changed payload, got %d", rrExpired.Code)
	}
	if rrExpired.Header().Get("ETag") == etag {
		t.Fatalf("expected new ETag after placement expired")
	}

	// Admin PATCH purges hotcache so subsequent public read reloads store.
	env.guard.setPrincipal(admin, permOperationsManage)
	newTitle := "Updated Banner"
	rrPatch := env.do(t, http.MethodPatch, "/api/v1/admin/site/placements/"+b1, map[string]any{"title": newTitle}, nil)
	if rrPatch.Code != http.StatusOK {
		t.Fatalf("PATCH placement status=%d body=%s", rrPatch.Code, rrPatch.Body.String())
	}
	env.guard.setPrincipal(nil)
	_ = env.do(t, http.MethodGet, "/api/v1/site/placements", nil, nil)
	if gotLoads := env.store.placementsLoads.Load(); gotLoads != 2 {
		t.Fatalf("expected cache purge after admin PATCH triggering 2nd store load, got %d", gotLoads)
	}
}

func TestContestWeightedScoringAndIdempotentRewardSettlement(t *testing.T) {
	env := newTestEnv(t)
	admin := &access.Principal{AccountID: "admin-1", UID: 1}
	user1 := &access.Principal{AccountID: "user-1", UID: 101}

	// Admin creates open contest: 60% judge, 40% popularity.
	env.guard.setPrincipal(admin, permOperationsManage)
	rrCreate := env.do(t, http.MethodPost, "/api/v1/admin/contests", map[string]any{
		"slug":               "summer-2026",
		"title":              "Summer Creation Contest",
		"tagNames":           []string{"Summer2026"},
		"status":             "open",
		"judgeWeightPercent": 60,
		"prizePoolCoins":     1500,
		"rewardTiers": []map[string]any{
			{"rankFrom": 1, "rankTo": 1, "coins": 1000, "badgeCode": "summer_gold", "title": "First Prize"},
			{"rankFrom": 2, "rankTo": 2, "coins": 500, "badgeCode": "summer_silver", "title": "Second Prize"},
		},
	}, nil)
	if rrCreate.Code != http.StatusCreated {
		t.Fatalf("create contest status=%d body=%s", rrCreate.Code, rrCreate.Body.String())
	}
	var cResp struct{ Data ContestData }
	_ = json.Unmarshal(rrCreate.Body.Bytes(), &cResp)
	contestID := cResp.Data.ID

	// User1 submits own work v-1 (accepted), cannot submit user-2's work v-9 (403).
	env.guard.setPrincipal(user1)
	rrOwn := env.do(t, http.MethodPost, "/api/v1/contests/"+contestID+"/entries", map[string]any{
		"workType": "video", "workRef": "v-1", "popularityScore": 60,
	}, nil)
	if rrOwn.Code != http.StatusCreated {
		t.Fatalf("submit own work status=%d body=%s", rrOwn.Code, rrOwn.Body.String())
	}
	var e1Resp struct{ Data ContestEntryData }
	_ = json.Unmarshal(rrOwn.Body.Bytes(), &e1Resp)
	entry1ID := e1Resp.Data.ID

	rrForeign := env.do(t, http.MethodPost, "/api/v1/contests/"+contestID+"/entries", map[string]any{
		"workType": "video", "workRef": "v-9",
	}, nil)
	if rrForeign.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for foreign work submission, got %d", rrForeign.Code)
	}

	// Admin tag-sync enrolls matching tag candidate & skips non-matching tag candidate.
	env.guard.setPrincipal(admin, permOperationsManage)
	rrSync := env.do(t, http.MethodPost, "/api/v1/admin/contests/"+contestID+"/sync-entries", map[string]any{
		"requireTagMatch": true,
		"candidates": []map[string]any{
			{"workType": "video", "workRef": "v-9", "workTitle": "Matched Work", "authorAccountId": "user-2", "authorUid": 102, "tags": []string{"summer2026"}, "popularityScore": 90},
			{"workType": "video", "workRef": "v-unmatched", "workTitle": "Other Work", "authorAccountId": "user-3", "authorUid": 103, "tags": []string{"unrelated"}, "popularityScore": 100},
		},
	}, nil)
	if rrSync.Code != http.StatusOK {
		t.Fatalf("sync entries status=%d body=%s", rrSync.Code, rrSync.Body.String())
	}
	var syncResp struct{ Data SyncContestEntriesData }
	_ = json.Unmarshal(rrSync.Body.Bytes(), &syncResp)
	if syncResp.Data.Enrolled != 1 || syncResp.Data.Skipped != 1 {
		t.Fatalf("expected enrolled=1 skipped=1, got %+v", syncResp.Data)
	}
	entry2ID := syncResp.Data.Entries[0].ID

	// Judge scores:
	// entry1: pop=60, judge=95 => 0.4*60 + 0.6*95 = 81.0 (Rank 1 -> 1000 coins)
	// entry2: pop=90, judge=70 => 0.4*90 + 0.6*70 = 78.0 (Rank 2 -> 500 coins)
	rrScore1 := env.do(t, http.MethodPost, "/api/v1/admin/contests/"+contestID+"/entries/"+entry1ID+"/score", map[string]any{"judgeScore": 95}, nil)
	rrScore2 := env.do(t, http.MethodPost, "/api/v1/admin/contests/"+contestID+"/entries/"+entry2ID+"/score", map[string]any{"judgeScore": 70}, nil)
	if rrScore1.Code != http.StatusOK || rrScore2.Code != http.StatusOK {
		t.Fatalf("scoring failed: %d / %d", rrScore1.Code, rrScore2.Code)
	}

	// Non-Bearer (cookie-only) admin session is rejected with 401 on RequireBearerOnly contest settlement!
	rrSettleCookie := env.do(t, http.MethodPost, "/api/v1/admin/contests/"+contestID+"/settle", nil, nil)
	if rrSettleCookie.Code != http.StatusUnauthorized {
		t.Fatalf("cookie-only settle status=%d want 401", rrSettleCookie.Code)
	}

	// Elevated Bearer admin session settles the contest: issues 2 rewards (1500 coins total) and credits growth.coins@1.
	env.guard.setPrincipal(&access.Principal{AccountID: "admin-1", UID: 1, AuthMethod: access.AuthBearer}, permOperationsManage)
	rrSettle1 := env.do(t, http.MethodPost, "/api/v1/admin/contests/"+contestID+"/settle", nil, nil)
	if rrSettle1.Code != http.StatusOK {
		t.Fatalf("settle1 status=%d body=%s", rrSettle1.Code, rrSettle1.Body.String())
	}
	var settle1 struct{ Data SettleContestData }
	_ = json.Unmarshal(rrSettle1.Body.Bytes(), &settle1)
	if settle1.Data.NewlyIssued != 2 || settle1.Data.AlreadyIssued != 0 || settle1.Data.TotalCoinsIssued != 1500 {
		t.Fatalf("unexpected settle1 outcome: %+v", settle1.Data)
	}
	if settle1.Data.Rewards[0].EntryID != entry1ID || settle1.Data.Rewards[0].Coins != 1000 {
		t.Fatalf("expected entry1 as rank 1 with 1000 coins, got %+v", settle1.Data.Rewards[0])
	}
	if len(env.store.coinCredits) != 2 {
		t.Fatalf("expected 2 coin credit calls, got %d", len(env.store.coinCredits))
	}

	// Second settlement is 100% IDEMPOTENT: zero new coin credits, alreadyIssued=2!
	rrSettle2 := env.do(t, http.MethodPost, "/api/v1/admin/contests/"+contestID+"/settle", nil, nil)
	if rrSettle2.Code != http.StatusOK {
		t.Fatalf("settle2 status=%d body=%s", rrSettle2.Code, rrSettle2.Body.String())
	}
	var settle2 struct{ Data SettleContestData }
	_ = json.Unmarshal(rrSettle2.Body.Bytes(), &settle2)
	if settle2.Data.NewlyIssued != 0 || settle2.Data.AlreadyIssued != 2 {
		t.Fatalf("expected idempotent settle2 newlyIssued=0 alreadyIssued=2, got %+v", settle2.Data)
	}
	if len(env.store.coinCredits) != 2 {
		t.Fatalf("idempotent re-settle MUST NOT double-credit coins, got %d credits", len(env.store.coinCredits))
	}

	// Admin rewards endpoint returns immutable ledger records.
	rrRewards := env.do(t, http.MethodGet, "/api/v1/admin/contests/"+contestID+"/rewards", nil, nil)
	if rrRewards.Code != http.StatusOK {
		t.Fatalf("GET rewards status=%d", rrRewards.Code)
	}
}

func TestEditorialDocsAndSupportTicketLifecycleWithInternalNoteRedaction(t *testing.T) {
	env := newTestEnv(t)
	adminOps := &access.Principal{AccountID: "admin-ops", UID: 1}
	adminSupport := &access.Principal{AccountID: "staff-1", UID: 2}
	user1 := &access.Principal{AccountID: "user-1", UID: 101}
	user2 := &access.Principal{AccountID: "user-2", UID: 102}

	// Editorial CMS: publish announcement + help doc, verify ETag + 304 + slug lookup.
	env.guard.setPrincipal(adminOps, permOperationsManage)
	rrDoc := env.do(t, http.MethodPost, "/api/v1/admin/site/docs", map[string]any{
		"docType": "help_doc", "slug": "upload-guide", "category": "creator",
		"title": "Video Upload Guide", "bodyMarkdown": "# How to upload", "published": true, "locale": "",
	}, nil)
	if rrDoc.Code != http.StatusCreated {
		t.Fatalf("create help doc status=%d body=%s", rrDoc.Code, rrDoc.Body.String())
	}
	env.guard.setPrincipal(nil)
	rrHelp := env.do(t, http.MethodGet, "/api/v1/site/help-docs/upload-guide?locale=ja", nil, nil)
	if rrHelp.Code != http.StatusOK || rrHelp.Header().Get("ETag") == "" {
		t.Fatalf("GET help doc by slug fallback failed: status=%d etag=%q", rrHelp.Code, rrHelp.Header().Get("ETag"))
	}
	rrHelp304 := env.do(t, http.MethodGet, "/api/v1/site/help-docs/upload-guide?locale=ja", nil, map[string]string{"If-None-Match": rrHelp.Header().Get("ETag")})
	if rrHelp304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 for help doc, got %d", rrHelp304.Code)
	}

	// Support tickets: user1 opens ticket, hits daily limit=2 on 3rd ticket.
	env.guard.setPrincipal(user1)
	rrT1 := env.do(t, http.MethodPost, "/api/v1/me/support-tickets", map[string]any{
		"category": "bug", "subject": "Player freezes", "body": "Video stalls at 10s.",
	}, nil)
	if rrT1.Code != http.StatusCreated {
		t.Fatalf("create ticket1 status=%d body=%s", rrT1.Code, rrT1.Body.String())
	}
	var t1Resp struct{ Data SupportTicketDetailData }
	_ = json.Unmarshal(rrT1.Body.Bytes(), &t1Resp)
	ticketID := t1Resp.Data.Ticket.ID

	_ = env.do(t, http.MethodPost, "/api/v1/me/support-tickets", map[string]any{
		"category": "suggestion", "subject": "Dark mode", "body": "Please add OLED black.",
	}, nil)
	rrLimit := env.do(t, http.MethodPost, "/api/v1/me/support-tickets", map[string]any{
		"category": "other", "subject": "Third today", "body": "Should exceed daily cap.",
	}, nil)
	if rrLimit.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 daily limit exceeded, got %d", rrLimit.Code)
	}

	// User2 cannot read user1's ticket (403 Forbidden).
	env.guard.setPrincipal(user2)
	rrForbidden := env.do(t, http.MethodGet, "/api/v1/me/support-tickets/"+ticketID, nil, nil)
	if rrForbidden.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-owner ticket view, got %d", rrForbidden.Code)
	}

	// Staff posts a PRIVATE internal note + a PUBLIC reply setting status="waiting_user".
	env.guard.setPrincipal(adminSupport, permSupportManage)
	rrNote := env.do(t, http.MethodPost, "/api/v1/admin/support-tickets/"+ticketID+"/messages", map[string]any{
		"body": "SECRET INTERNAL ESCALATION NOTE", "internalNote": true,
	}, nil)
	if rrNote.Code != http.StatusCreated {
		t.Fatalf("staff internal note status=%d", rrNote.Code)
	}
	rrStaffReply := env.do(t, http.MethodPost, "/api/v1/admin/support-tickets/"+ticketID+"/messages", map[string]any{
		"body": "Could you share your browser version?", "internalNote": false, "status": "waiting_user",
	}, nil)
	if rrStaffReply.Code != http.StatusCreated {
		t.Fatalf("staff reply status=%d", rrStaffReply.Code)
	}

	// Admin GET sees all 3 messages including internalNote.
	rrAdminView := env.do(t, http.MethodGet, "/api/v1/admin/support-tickets/"+ticketID, nil, nil)
	if rrAdminView.Code != http.StatusOK || !strings.Contains(rrAdminView.Body.String(), "SECRET INTERNAL ESCALATION NOTE") {
		t.Fatalf("expected admin to see internal note, status=%d body=%s", rrAdminView.Code, rrAdminView.Body.String())
	}

	// User1 GET sees ONLY 2 messages and internal note is COMPLETELY REDACTED!
	env.guard.setPrincipal(user1)
	rrUserView := env.do(t, http.MethodGet, "/api/v1/me/support-tickets/"+ticketID, nil, nil)
	if rrUserView.Code != http.StatusOK {
		t.Fatalf("user view status=%d", rrUserView.Code)
	}
	if strings.Contains(rrUserView.Body.String(), "SECRET INTERNAL ESCALATION NOTE") {
		t.Fatalf("SECURITY VIOLATION: staff internal note leaked to user: %s", rrUserView.Body.String())
	}
	var userView struct{ Data SupportTicketDetailData }
	_ = json.Unmarshal(rrUserView.Body.Bytes(), &userView)
	if len(userView.Data.Messages) != 2 || userView.Data.Ticket.Status != api.TicketStatusWaitingUser {
		t.Fatalf("unexpected user ticket view: status=%s msgs=%d", userView.Data.Ticket.Status, len(userView.Data.Messages))
	}

	// User1 replies -> ticket automatically reopens from waiting_user to open!
	rrReopen := env.do(t, http.MethodPost, "/api/v1/me/support-tickets/"+ticketID+"/messages", map[string]any{
		"body": "Using Firefox 130.",
	}, nil)
	if rrReopen.Code != http.StatusCreated {
		t.Fatalf("user reply status=%d body=%s", rrReopen.Code, rrReopen.Body.String())
	}
	var reopenResp struct{ Data SupportTicketDetailData }
	_ = json.Unmarshal(rrReopen.Body.Bytes(), &reopenResp)
	if reopenResp.Data.Ticket.Status != api.TicketStatusOpen {
		t.Fatalf("expected user reply to reopen waiting_user -> open, got %q", reopenResp.Data.Ticket.Status)
	}

	// Admin closes ticket -> subsequent user reply returns 409 Conflict.
	env.guard.setPrincipal(adminSupport, permSupportManage)
	rrClose := env.do(t, http.MethodPatch, "/api/v1/admin/support-tickets/"+ticketID, map[string]any{"status": "closed"}, nil)
	if rrClose.Code != http.StatusOK {
		t.Fatalf("close ticket status=%d", rrClose.Code)
	}
	env.guard.setPrincipal(user1)
	rrClosedReply := env.do(t, http.MethodPost, "/api/v1/me/support-tickets/"+ticketID+"/messages", map[string]any{"body": "Too late"}, nil)
	if rrClosedReply.Code != http.StatusConflict {
		t.Fatalf("expected 409 on closed ticket reply, got %d", rrClosedReply.Code)
	}
}

func TestStatusPageHealthSamplingUptimeIncidentsAndETag(t *testing.T) {
	env := newTestEnv(t)
	admin := &access.Principal{AccountID: "admin-1", UID: 1}
	env.guard.setPrincipal(admin, permOperationsManage)

	// Trigger 3 operational samples + 1 outage sample for database => 75% 24h uptime.
	for range 3 {
		env.clock.Advance(time.Minute)
		rr := env.do(t, http.MethodPost, "/api/v1/admin/status/sample", nil, nil)
		if rr.Code != http.StatusCreated {
			t.Fatalf("sample status=%d body=%s", rr.Code, rr.Body.String())
		}
	}
	env.clock.Advance(time.Minute)
	env.store.pingErr = errors.New("primary unreachable")
	rrOutage := env.do(t, http.MethodPost, "/api/v1/admin/status/sample", nil, nil)
	if rrOutage.Code != http.StatusCreated {
		t.Fatalf("outage sample status=%d", rrOutage.Code)
	}

	// Public GET /api/v1/status returns outage overall, database uptime=75.0%, strong ETag + 304.
	env.guard.setPrincipal(nil)
	rrStatus := env.do(t, http.MethodGet, "/api/v1/status", nil, nil)
	if rrStatus.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/status failed: %d body=%s", rrStatus.Code, rrStatus.Body.String())
	}
	etag := rrStatus.Header().Get("ETag")
	if etag == "" || strings.HasPrefix(etag, "W/") {
		t.Fatalf("expected strong ETag on /api/v1/status, got %q", etag)
	}
	var stResp struct{ Data StatusSummaryData }
	_ = json.Unmarshal(rrStatus.Body.Bytes(), &stResp)
	if stResp.Data.OverallStatus != api.HealthOutage {
		t.Fatalf("expected overallStatus=outage, got %q", stResp.Data.OverallStatus)
	}
	if len(stResp.Data.Components) != 5 || stResp.Data.Components[0].Component != api.ComponentDatabase || stResp.Data.Components[0].Uptime24hPercent != 75.0 {
		t.Fatalf("expected database 75.0%% uptime, got %+v", stResp.Data.Components)
	}

	rrStatus304 := env.do(t, http.MethodGet, "/api/v1/status", nil, map[string]string{"If-None-Match": etag})
	if rrStatus304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 on /api/v1/status, got %d", rrStatus304.Code)
	}

	// Recover DB and publish an incident, then resolve it via updates endpoint.
	env.guard.setPrincipal(admin, permOperationsManage)
	env.store.pingErr = nil
	env.clock.Advance(time.Minute)
	_ = env.do(t, http.MethodPost, "/api/v1/admin/status/sample", nil, nil)

	rrInc := env.do(t, http.MethodPost, "/api/v1/admin/status/incidents", map[string]any{
		"title":              "Database failover maintenance",
		"severity":           "major",
		"affectedComponents": []string{"database"},
		"message":            "Investigating elevated latency.",
	}, nil)
	if rrInc.Code != http.StatusCreated {
		t.Fatalf("create incident status=%d body=%s", rrInc.Code, rrInc.Body.String())
	}
	var incResp struct{ Data StatusIncidentData }
	_ = json.Unmarshal(rrInc.Body.Bytes(), &incResp)
	incID := incResp.Data.ID

	// While active, incident escalates overallStatus from operational -> degraded.
	env.guard.setPrincipal(nil)
	rrDeg := env.do(t, http.MethodGet, "/api/v1/status", nil, nil)
	var degResp struct{ Data StatusSummaryData }
	_ = json.Unmarshal(rrDeg.Body.Bytes(), &degResp)
	if degResp.Data.OverallStatus != api.HealthDegraded || len(degResp.Data.ActiveIncidents) != 1 {
		t.Fatalf("expected active major incident to set overallStatus=degraded, got %+v", degResp.Data)
	}

	// Resolve incident via timeline update -> overallStatus returns to operational!
	env.guard.setPrincipal(admin, permOperationsManage)
	rrRes := env.do(t, http.MethodPost, "/api/v1/admin/status/incidents/"+incID+"/updates", map[string]any{
		"status": "resolved", "message": "Failover completed and latency normalized.",
	}, nil)
	if rrRes.Code != http.StatusCreated {
		t.Fatalf("resolve incident status=%d body=%s", rrRes.Code, rrRes.Body.String())
	}
	env.guard.setPrincipal(nil)
	rrOk := env.do(t, http.MethodGet, "/api/v1/status", nil, nil)
	var okResp struct{ Data StatusSummaryData }
	_ = json.Unmarshal(rrOk.Body.Bytes(), &okResp)
	if okResp.Data.OverallStatus != api.HealthOperational || len(okResp.Data.ActiveIncidents) != 0 {
		t.Fatalf("expected operational status with 0 active incidents after resolve, got %+v", okResp.Data)
	}
}
