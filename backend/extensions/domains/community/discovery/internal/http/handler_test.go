package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/ranking"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/worker"
)

type fixedClock struct{ t time.Time }

func (f fixedClock) Now() time.Time { return f.t }

type testResponder struct{}

func (testResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}

func (testResponder) Created(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}

func (testResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (testResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{
		Error: transport.ErrorBody{
			Code:    spec.Code,
			Message: spec.Message,
			Details: spec.Details,
		},
	})
}

func (testResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type fakeGuard struct {
	principal *access.Principal
	perms     map[string]bool
}

func (g *fakeGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.principal) }
}
func (g *fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if g.principal == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r, *g.principal)
	}
}
func (g *fakeGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(next)
}
func (g *fakeGuard) RequirePermission(perm string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if g.principal == nil || !g.perms[perm] {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next(w, r, *g.principal)
	}
}
func (g *fakeGuard) CheckCompliance(_ http.ResponseWriter, _ *http.Request, p *access.Principal, _ string, _ bool) (access.ComplianceDecision, bool) {
	return access.ComplianceDecision{Allowed: true, YouthOnly: p != nil && p.YouthMode}, true
}

type spyAudit struct {
	events []audit.Event
}

func (s *spyAudit) Record(_ context.Context, ev audit.Event) error {
	s.events = append(s.events, ev)
	return nil
}

type memCacheNS struct {
	mu      sync.Mutex
	entries map[string]any
	deletes []string
	purges  int
}

func (m *memCacheNS) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	m.mu.Lock()
	if v, ok := m.entries[key]; ok {
		m.mu.Unlock()
		return v, nil
	}
	m.mu.Unlock()
	e, err := load(ctx)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	if m.entries == nil {
		m.entries = map[string]any{}
	}
	m.entries[key] = e.Value
	m.mu.Unlock()
	return e.Value, nil
}
func (m *memCacheNS) Get(ctx context.Context, key string) (any, bool) {
	_ = ctx
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.entries[key]
	return v, ok
}
func (m *memCacheNS) Set(_ context.Context, key string, entry hotcache.Entry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.entries == nil {
		m.entries = map[string]any{}
	}
	m.entries[key] = entry.Value
}
func (m *memCacheNS) Delete(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.entries, key)
	m.deletes = append(m.deletes, key)
}
func (m *memCacheNS) Purge() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries = map[string]any{}
	m.purges++
}

type memCacheFactory struct {
	mu  sync.Mutex
	nss map[string]*memCacheNS
}

func (f *memCacheFactory) Namespace(spec hotcache.Spec) (hotcache.Namespace, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.nss == nil {
		f.nss = map[string]*memCacheNS{}
	}
	ns := &memCacheNS{entries: map[string]any{}}
	f.nss[spec.Name] = ns
	return ns, nil
}

type fakePrefs struct {
	noRelated    map[string]bool
	interestTags map[string][]string
}

func (f fakePrefs) PreferencesByAccountID(_ context.Context, _ string) (httpapi.UserPreferences, bool, error) {
	return httpapi.UserPreferences{Locale: "en"}, true, nil
}
func (f fakePrefs) NoRelatedVideos(_ context.Context, accountID string) (bool, error) {
	return f.noRelated[accountID], nil
}
func (f fakePrefs) InterestTags(_ context.Context, accountID string) ([]string, error) {
	return f.interestTags[accountID], nil
}

type fakePolicy struct {
	blockedAuthors map[string][]string
}

func (f fakePolicy) ForAccount(_ context.Context, accountID string) (httpapi.BlockRuleSet, error) {
	var ptrs []*string
	for _, a := range f.blockedAuthors[accountID] {
		s := a
		ptrs = append(ptrs, &s)
	}
	return httpapi.BlockRuleSet{Viewer: accountID, Authors: ptrs}, nil
}
func (f fakePolicy) TextFilter(_ context.Context, _ string) (func(string) bool, error) {
	return nil, nil
}

type stubRuntimeCfg struct {
	raw []byte
}

func (s stubRuntimeCfg) GetRaw(_ context.Context, _ string) ([]byte, int64, bool, error) {
	if len(s.raw) == 0 {
		return nil, 0, false, nil
	}
	return s.raw, 1, true, nil
}

// memStore is a complete in-memory implementation of api.Store for HTTP handler testing.
type memStore struct {
	mu           sync.Mutex
	partitions   map[string]api.Partition
	items        map[string]api.DiscoveryItem
	interactions []api.Interaction
	exposures    map[string]map[string]int64
	negatives    []api.NegativeSignal
	rankings     map[string][]api.RankingEntry
	snapshots    map[string]api.HourlySnapshot
	weeklyPicks  map[int]api.WeeklyPickIssue
	geoItems     []api.GeoItem
	seq          int
}

func newMemStore() *memStore {
	return &memStore{
		partitions:  map[string]api.Partition{},
		items:       map[string]api.DiscoveryItem{},
		exposures:   map[string]map[string]int64{},
		rankings:    map[string][]api.RankingEntry{},
		snapshots:   map[string]api.HourlySnapshot{},
		weeklyPicks: map[int]api.WeeklyPickIssue{},
	}
}

func (m *memStore) ValidatePartition(_ context.Context, p, sp string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	parent, ok := m.partitions[p]
	if !ok || parent.Level != 1 || !parent.Visible {
		return false, nil
	}
	if sp == "" {
		return true, nil
	}
	child, ok := m.partitions[sp]
	return ok && child.Level == 2 && child.ParentSlug == p && child.Visible, nil
}

func (m *memStore) GetPartitionBySlug(ctx context.Context, slug string) (api.PartitionInfo, bool, error) {
	p, err := m.GetPartition(ctx, slug)
	if err != nil {
		return api.PartitionInfo{}, false, nil
	}
	return api.PartitionInfo{
		Slug: p.Slug, ParentSlug: p.ParentSlug, Level: p.Level, Titles: maps.Clone(p.Titles),
		Description: p.Description, Icon: p.Icon, SortOrder: p.SortOrder, Visible: p.Visible, AgeRating: p.AgeRating,
	}, true, nil
}

func (m *memStore) ListVisiblePartitions(ctx context.Context) ([]api.PartitionInfo, error) {
	rows, _ := m.ListPartitions(ctx, false)
	out := make([]api.PartitionInfo, 0, len(rows))
	for _, p := range rows {
		out = append(out, api.PartitionInfo{
			Slug: p.Slug, ParentSlug: p.ParentSlug, Level: p.Level, Titles: maps.Clone(p.Titles),
			Description: p.Description, Icon: p.Icon, SortOrder: p.SortOrder, Visible: p.Visible, AgeRating: p.AgeRating,
		})
	}
	return out, nil
}

func (m *memStore) ListPartitions(_ context.Context, includeHidden bool) ([]api.Partition, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.Partition
	for _, p := range m.partitions {
		if !includeHidden && !p.Visible {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

func (m *memStore) GetPartition(_ context.Context, slug string) (api.Partition, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.partitions[slug]
	if !ok {
		return api.Partition{}, api.ErrPartitionNotFound
	}
	return p, nil
}

func (m *memStore) CreatePartition(_ context.Context, p api.Partition) (api.Partition, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.partitions[p.Slug]; exists {
		return api.Partition{}, api.ErrPartitionSlugTaken
	}
	if p.Level == 2 {
		parent, ok := m.partitions[p.ParentSlug]
		if !ok || parent.Level != 1 {
			return api.Partition{}, api.ErrParentPartitionBad
		}
	}
	m.partitions[p.Slug] = p
	return p, nil
}

func (m *memStore) UpdatePartition(_ context.Context, slug string, patch api.PartitionPatch) (api.Partition, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.partitions[slug]
	if !ok {
		return api.Partition{}, api.ErrPartitionNotFound
	}
	if patch.Titles != nil {
		p.Titles = maps.Clone(patch.Titles)
	}
	if patch.Description != nil {
		p.Description = *patch.Description
	}
	if patch.SortOrder != nil {
		p.SortOrder = *patch.SortOrder
	}
	if patch.Visible != nil {
		p.Visible = *patch.Visible
	}
	p.UpdatedAt = patch.UpdatedAt
	m.partitions[slug] = p
	return p, nil
}

func (m *memStore) DeletePartition(_ context.Context, slug string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.partitions[slug]; !ok {
		return api.ErrPartitionNotFound
	}
	for _, p := range m.partitions {
		if p.ParentSlug == slug {
			return api.ErrPartitionHasChildren
		}
	}
	delete(m.partitions, slug)
	return nil
}

func (m *memStore) UpsertCatalogItem(ctx context.Context, in api.CatalogItemInput) error {
	_, err := m.UpsertItem(ctx, api.DiscoveryItem{
		ItemKey: api.MakeItemKey(in.Kind, in.TargetID), Kind: in.Kind, TargetID: in.TargetID,
		ShortCode: in.ShortCode, Title: in.Title, Summary: in.Summary, AuthorAccountID: in.AuthorAccountID,
		AuthorUID: in.AuthorUID, AuthorFollowers: in.AuthorFollowers, Partition: in.Partition,
		SubPartition: in.SubPartition, Tags: in.Tags, Topics: in.Topics, AgeRating: in.AgeRating,
		YouthApproved: in.YouthApproved, Status: in.Status, Views: in.Views, Likes: in.Likes,
		Coins: in.Coins, Favorites: in.Favorites, Comments: in.Comments, Reposts: in.Reposts,
		PublishedAt: in.PublishedAt,
	})
	return err
}

func (m *memStore) RemoveCatalogItem(_ context.Context, kind, targetID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.items, api.MakeItemKey(kind, targetID))
	return nil
}

func (m *memStore) DeleteItem(_ context.Context, kind, targetID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := api.MakeItemKey(kind, targetID)
	if _, ok := m.items[k]; !ok {
		return api.ErrItemNotFound
	}
	delete(m.items, k)
	return nil
}

func (m *memStore) UpsertItem(_ context.Context, item api.DiscoveryItem) (api.DiscoveryItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if item.ItemKey == "" {
		item.ItemKey = api.MakeItemKey(item.Kind, item.TargetID)
	}
	if item.Status == "" {
		item.Status = api.ItemStatusActive
	}
	if item.AgeRating == "" {
		item.AgeRating = access.RatingAll
	}
	m.items[item.ItemKey] = item
	return item, nil
}

func (m *memStore) GetItem(_ context.Context, kind, targetID string) (api.DiscoveryItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	it, ok := m.items[api.MakeItemKey(kind, targetID)]
	if !ok {
		return api.DiscoveryItem{}, api.ErrItemNotFound
	}
	return it, nil
}

func (m *memStore) GetItemByRef(_ context.Context, kind, ref string) (api.DiscoveryItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, it := range m.items {
		if it.Kind == kind && (it.TargetID == ref || (it.ShortCode != "" && it.ShortCode == ref)) {
			return it, nil
		}
	}
	return api.DiscoveryItem{}, api.ErrItemNotFound
}

func (m *memStore) BatchGetItems(_ context.Context, keys []string) (map[string]api.DiscoveryItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]api.DiscoveryItem, len(keys))
	for _, k := range keys {
		if it, ok := m.items[k]; ok {
			out[k] = it
		}
	}
	return out, nil
}

func (m *memStore) ListCandidateItems(_ context.Context, q api.ItemQuery) ([]api.DiscoveryItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	exclude := map[string]bool{}
	for _, k := range q.ExcludeKeys {
		exclude[k] = true
	}
	var out []api.DiscoveryItem
	for _, it := range m.items {
		if it.Status != api.ItemStatusActive || exclude[it.ItemKey] {
			continue
		}
		if q.Kind != "" && it.Kind != q.Kind {
			continue
		}
		if q.Partition != "" && it.Partition != q.Partition && it.SubPartition != q.Partition {
			continue
		}
		if q.MaxFollowers != nil && it.AuthorFollowers > *q.MaxFollowers {
			continue
		}
		if q.MinPublished > 0 && it.PublishedAt < q.MinPublished {
			continue
		}
		if q.YouthOnly && (!it.YouthApproved || it.AgeRating != access.RatingAll) {
			continue
		}
		out = append(out, it)
	}
	return out, nil
}

func (m *memStore) ListAdminItems(_ context.Context, q api.AdminItemQuery) ([]api.DiscoveryItem, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.DiscoveryItem
	needle := strings.ToLower(strings.TrimSpace(q.Query))
	for _, it := range m.items {
		if q.Kind != "" && it.Kind != q.Kind {
			continue
		}
		if q.Partition != "" && it.Partition != q.Partition && it.SubPartition != q.Partition {
			continue
		}
		if q.Status != "" && q.Status != "all" && it.Status != q.Status {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(it.Title), needle) && !strings.Contains(strings.ToLower(it.TargetID), needle) {
			continue
		}
		out = append(out, it)
	}
	total := int64(len(out))
	start := (q.Page - 1) * q.PageSize
	if start > len(out) {
		start = len(out)
	}
	end := min(start+q.PageSize, len(out))
	return out[start:end], total, nil
}

func (m *memStore) RecordSignal(_ context.Context, inter api.Interaction) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if it, ok := m.items[inter.ItemKey]; ok {
		if inter.Partition == "" {
			inter.Partition = it.Partition
		}
		if len(inter.Tags) == 0 {
			inter.Tags = slices.Clone(it.Tags)
		}
		switch inter.Signal {
		case api.SignalClick:
			it.Views++
		case api.SignalLike:
			it.Likes++
		case api.SignalCoin:
			it.Coins++
		case api.SignalFavorite:
			it.Favorites++
		}
		m.items[inter.ItemKey] = it
	}
	m.interactions = append(m.interactions, inter)
	return nil
}

func (m *memStore) ListUserInteractions(_ context.Context, accountID string, limit int) ([]api.Interaction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.Interaction
	for _, inter := range m.interactions {
		if inter.AccountID == accountID {
			out = append(out, inter)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *memStore) ListItemCoInteractions(_ context.Context, itemKeys []string, excludeAccountID string, _ int) ([]api.Interaction, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	keySet := map[string]bool{}
	for _, k := range itemKeys {
		keySet[k] = true
	}
	peers := map[string]bool{}
	for _, inter := range m.interactions {
		if inter.AccountID != excludeAccountID && keySet[inter.ItemKey] {
			peers[inter.AccountID] = true
		}
	}
	var out []api.Interaction
	for _, inter := range m.interactions {
		if peers[inter.AccountID] {
			out = append(out, inter)
		}
	}
	return out, nil
}

func (m *memStore) ListRecentExposures(_ context.Context, accountID string, sinceMillis int64) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var keys []string
	for k, servedAt := range m.exposures[accountID] {
		if servedAt >= sinceMillis {
			keys = append(keys, k)
		}
	}
	return keys, nil
}

func (m *memStore) RecordExposures(_ context.Context, exps []api.Exposure) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range exps {
		if m.exposures[e.AccountID] == nil {
			m.exposures[e.AccountID] = map[string]int64{}
		}
		m.exposures[e.AccountID][e.ItemKey] = e.ServedAt
	}
	return nil
}

func (m *memStore) CreateNegativeSignal(_ context.Context, sig api.NegativeSignal) (api.NegativeSignal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seq++
	sig.FeedbackID = fmt.Sprintf("fb-%d", m.seq)
	m.negatives = append(m.negatives, sig)
	return sig, nil
}

func (m *memStore) ListNegativeSignals(_ context.Context, accountID string, page, pageSize int) ([]api.NegativeSignal, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var all []api.NegativeSignal
	for _, s := range m.negatives {
		if s.AccountID == accountID {
			all = append(all, s)
		}
	}
	total := int64(len(all))
	start := (page - 1) * pageSize
	if start >= len(all) {
		return nil, total, nil
	}
	return all[start:min(start+pageSize, len(all))], total, nil
}

func (m *memStore) ListAllNegativeSignals(_ context.Context, accountID string) ([]api.NegativeSignal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.NegativeSignal
	for _, s := range m.negatives {
		if s.AccountID == accountID {
			out = append(out, s)
		}
	}
	return out, nil
}

func (m *memStore) DeleteNegativeSignal(_ context.Context, accountID, feedbackID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, s := range m.negatives {
		if s.AccountID == accountID && s.FeedbackID == feedbackID {
			m.negatives = append(m.negatives[:i], m.negatives[i+1:]...)
			return nil
		}
	}
	return api.ErrFeedbackNotFound
}

func (m *memStore) ReplaceBoardRankings(_ context.Context, board, partition string, entries []api.RankingEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rankings[board+":"+partition] = slices.Clone(entries)
	return nil
}

func (m *memStore) ListRankings(_ context.Context, q api.RankingQuery) ([]api.RankingEntry, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	raw := m.rankings[q.Board+":"+q.Partition]
	var filtered []api.RankingEntry
	for _, r := range raw {
		if q.YouthOnly && (!r.Item.YouthApproved || r.Item.AgeRating != access.RatingAll) {
			continue
		}
		filtered = append(filtered, r)
	}
	total := int64(len(filtered))
	start := (q.Page - 1) * q.PageSize
	if start >= len(filtered) {
		return nil, total, nil
	}
	return filtered[start:min(start+q.PageSize, len(filtered))], total, nil
}

func (m *memStore) GetLatestHourlySnapshots(_ context.Context, keys []string) (map[string]api.HourlySnapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]api.HourlySnapshot{}
	for _, k := range keys {
		if s, ok := m.snapshots[k]; ok {
			out[k] = s
		}
	}
	return out, nil
}

func (m *memStore) UpsertHourlySnapshots(_ context.Context, snaps []api.HourlySnapshot) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range snaps {
		m.snapshots[s.ItemKey] = s
	}
	return nil
}

func (m *memStore) ListSurgingSnapshots(_ context.Context, kind, partition string, hourBucket int64, limit int) ([]api.HourlySnapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.HourlySnapshot
	for _, s := range m.snapshots {
		if s.VelocityScore <= 0 || s.HourBucket < hourBucket {
			continue
		}
		if kind != "" && s.Kind != kind {
			continue
		}
		if partition != "" && s.Partition != partition {
			continue
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b api.HourlySnapshot) int {
		if a.VelocityScore > b.VelocityScore {
			return -1
		}
		if a.VelocityScore < b.VelocityScore {
			return 1
		}
		return strings.Compare(a.ItemKey, b.ItemKey)
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *memStore) CreateWeeklyPick(_ context.Context, issue api.WeeklyPickIssue) (api.WeeklyPickIssue, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.weeklyPicks[issue.IssueNumber]; exists {
		return api.WeeklyPickIssue{}, api.ErrWeeklyPickExists
	}
	m.weeklyPicks[issue.IssueNumber] = issue
	return issue, nil
}

func (m *memStore) GetWeeklyPick(_ context.Context, issueNumber int, includeDraft bool) (api.WeeklyPickIssue, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	it, ok := m.weeklyPicks[issueNumber]
	if !ok || (!includeDraft && it.Status != api.WeeklyPickPublished) {
		return api.WeeklyPickIssue{}, api.ErrWeeklyPickNotFound
	}
	return it, nil
}

func (m *memStore) ListWeeklyPicks(_ context.Context, includeDraft bool, page, pageSize int) ([]api.WeeklyPickIssue, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var all []api.WeeklyPickIssue
	for _, it := range m.weeklyPicks {
		if !includeDraft && it.Status != api.WeeklyPickPublished {
			continue
		}
		all = append(all, it)
	}
	slices.SortFunc(all, func(a, b api.WeeklyPickIssue) int { return b.IssueNumber - a.IssueNumber })
	total := int64(len(all))
	start := (page - 1) * pageSize
	if start >= len(all) {
		return nil, total, nil
	}
	return all[start:min(start+pageSize, len(all))], total, nil
}

func (m *memStore) UpdateWeeklyPick(_ context.Context, issueNumber int, patch api.WeeklyPickPatch) (api.WeeklyPickIssue, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	it, ok := m.weeklyPicks[issueNumber]
	if !ok {
		return api.WeeklyPickIssue{}, api.ErrWeeklyPickNotFound
	}
	if patch.Title != nil {
		it.Title = *patch.Title
	}
	if patch.Subtitle != nil {
		it.Subtitle = *patch.Subtitle
	}
	if patch.Status != nil {
		it.Status = *patch.Status
	}
	if patch.ItemsSet {
		it.Items = slices.Clone(patch.Items)
	}
	it.UpdatedAt = patch.UpdatedAt
	m.weeklyPicks[issueNumber] = it
	return it, nil
}

func (m *memStore) DeleteWeeklyPick(_ context.Context, issueNumber int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.weeklyPicks[issueNumber]; !ok {
		return api.ErrWeeklyPickNotFound
	}
	delete(m.weeklyPicks, issueNumber)
	return nil
}

func (m *memStore) CreateGeoItem(_ context.Context, item api.GeoItem) (api.GeoItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seq++
	item.GeoItemID = fmt.Sprintf("geo-%d", m.seq)
	m.geoItems = append(m.geoItems, item)
	return item, nil
}

func (m *memStore) QueryNearbyGeoItems(_ context.Context, q api.NearbyQuery) ([]api.GeoItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cellSet := map[string]bool{}
	for _, c := range q.Cells {
		cellSet[c] = true
	}
	var out []api.GeoItem
	for _, g := range m.geoItems {
		if q.Kind != "" && g.Kind != q.Kind {
			continue
		}
		if q.YouthOnly && (!g.YouthApproved || g.AgeRating != access.RatingAll) {
			continue
		}
		if len(q.Cells) > 0 {
			var code string
			switch q.Precision {
			case 4:
				code = g.GeoHash4
			case 5:
				code = g.GeoHash5
			case 6:
				code = g.GeoHash6
			case 9:
				code = g.GeoHash9
			default:
				if len(g.GeoHash9) >= q.Precision {
					code = g.GeoHash9[:q.Precision]
				}
			}
			if !cellSet[code] {
				continue
			}
		} else if q.CityCode != "" && g.CityCode != q.CityCode {
			continue
		}
		out = append(out, g)
	}
	return out, nil
}

func (m *memStore) ExportAccountData(_ context.Context, _ string) (api.ExportBundle, error) {
	return api.ExportBundle{}, nil
}
func (m *memStore) CleanupAccountData(_ context.Context, _ string) error { return nil }

type routeMux struct {
	mux *http.ServeMux
}

func (r routeMux) AddRoute(rt transport.Route) error {
	r.mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	return nil
}

type testEnv struct {
	store  *memStore
	guard  *fakeGuard
	audit  *spyAudit
	cache  *memCacheFactory
	prefs  *fakePrefs
	policy *fakePolicy
	cfg    *stubRuntimeCfg
	now    time.Time
	mux    *http.ServeMux
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	now := time.Date(2026, 6, 1, 15, 0, 0, 0, time.UTC)
	env := &testEnv{
		store:  newMemStore(),
		guard:  &fakeGuard{perms: map[string]bool{}},
		audit:  &spyAudit{},
		cache:  &memCacheFactory{},
		prefs:  &fakePrefs{noRelated: map[string]bool{}, interestTags: map[string][]string{}},
		policy: &fakePolicy{blockedAuthors: map[string][]string{}},
		cfg:    &stubRuntimeCfg{},
		now:    now,
		mux:    http.NewServeMux(),
	}
	h := httpapi.Handlers{
		Store:         env.store,
		Guard:         env.guard,
		Responder:     testResponder{},
		RuntimeCfg:    env.cfg,
		HotCache:      env.cache,
		ContentPolicy: env.policy,
		Preferences:   env.prefs,
		Audit:         env.audit,
		Clock:         fixedClock{t: now},
	}
	if err := h.Register(routeMux{mux: env.mux}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	return env
}

func (e *testEnv) do(method, target string, body any, headers map[string]string) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, target, &buf)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func TestPartitionsTwoLevelCRUDETagAndRBAC(t *testing.T) {
	env := newTestEnv(t)
	env.guard.principal = &access.Principal{AccountID: "admin-1", UID: 1}
	env.guard.perms["admin.partitions.write"] = true

	// Create level-1 parent partition.
	res := env.do(http.MethodPost, "/api/v1/admin/partitions", map[string]any{
		"slug":      "anime",
		"level":     1,
		"titles":    map[string]string{"en": "Anime", "zh-Hans": "动画"},
		"sortOrder": 10,
	}, nil)
	if res.Code != http.StatusCreated {
		t.Fatalf("create parent status=%d body=%s", res.Code, res.Body.String())
	}

	// Create level-2 visible child and hidden child.
	res = env.do(http.MethodPost, "/api/v1/admin/partitions", map[string]any{
		"slug":       "anime-mmd",
		"parentSlug": "anime",
		"level":      2,
		"titles":     map[string]string{"en": "MMD"},
		"sortOrder":  10,
	}, nil)
	if res.Code != http.StatusCreated {
		t.Fatalf("create child status=%d body=%s", res.Code, res.Body.String())
	}
	hidden := false
	res = env.do(http.MethodPost, "/api/v1/admin/partitions", map[string]any{
		"slug":       "anime-beta",
		"parentSlug": "anime",
		"level":      2,
		"titles":     map[string]string{"en": "Beta"},
		"visible":    &hidden,
		"sortOrder":  20,
	}, nil)
	if res.Code != http.StatusCreated {
		t.Fatalf("create hidden child status=%d", res.Code)
	}

	// Deleting parent with children must fail 409.
	if res = env.do(http.MethodDelete, "/api/v1/admin/partitions/anime", nil, nil); res.Code != http.StatusConflict {
		t.Fatalf("expected 409 when deleting non-empty parent, got %d", res.Code)
	}

	// Public tree excludes hidden child and returns ETag + 304 on If-None-Match.
	env.guard.principal = nil
	res = env.do(http.MethodGet, "/api/v1/partitions", nil, nil)
	if res.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/partitions status=%d", res.Code)
	}
	etag := res.Header().Get("ETag")
	if etag == "" {
		t.Fatal("missing ETag header on GET /api/v1/partitions")
	}
	var treeEnv struct {
		Data []httpapi.PartitionDTO `json:"data"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &treeEnv)
	if len(treeEnv.Data) != 1 || len(treeEnv.Data[0].Children) != 1 || treeEnv.Data[0].Children[0].Slug != "anime-mmd" {
		t.Fatalf("unexpected public tree: %+v", treeEnv.Data)
	}

	res304 := env.do(http.MethodGet, "/api/v1/partitions", nil, map[string]string{"If-None-Match": etag})
	if res304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified on matching ETag, got %d", res304.Code)
	}

	// Anonymous includeHidden=true must be rejected 403.
	if res := env.do(http.MethodGet, "/api/v1/partitions?includeHidden=true", nil, nil); res.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for anonymous includeHidden=true, got %d", res.Code)
	}

	// Admin includeHidden=true sees both children.
	env.guard.principal = &access.Principal{AccountID: "admin-1", UID: 1}
	res = env.do(http.MethodGet, "/api/v1/partitions?includeHidden=true", nil, nil)
	if res.Code != http.StatusOK {
		t.Fatalf("admin includeHidden status=%d", res.Code)
	}
	_ = json.Unmarshal(res.Body.Bytes(), &treeEnv)
	if len(treeEnv.Data[0].Children) != 2 {
		t.Fatalf("expected 2 children with includeHidden=true, got %d", len(treeEnv.Data[0].Children))
	}

	// Update + delete children then parent, verifying audit actions.
	if res := env.do(http.MethodPatch, "/api/v1/admin/partitions/anime-beta", map[string]any{"sortOrder": 5}, nil); res.Code != http.StatusOK {
		t.Fatalf("patch child status=%d", res.Code)
	}
	if res := env.do(http.MethodDelete, "/api/v1/admin/partitions/anime-beta", nil, nil); res.Code != http.StatusNoContent {
		t.Fatalf("delete child status=%d", res.Code)
	}
	if len(env.audit.events) < 5 {
		t.Fatalf("expected >=5 audit events, got %d", len(env.audit.events))
	}
}

func TestForYouNegativeFeedbackCacheEvictionRelatedOptOutAndCompliance(t *testing.T) {
	env := newTestEnv(t)
	nowMs := env.now.UnixMilli()

	// Seed items via admin upsert.
	env.guard.principal = &access.Principal{AccountID: "admin-1", UID: 1}
	env.guard.perms["admin.discovery.curate"] = true

	seedItems := []map[string]any{
		{"kind": "video", "targetId": "v-seed", "shortCode": "BVseed", "title": "MMD Dance", "authorAccountId": "auth-1", "authorUid": 101, "authorFollowers": 5000, "partition": "anime", "subPartition": "anime-mmd", "tags": []string{"mmd", "vocaloid"}, "views": 500, "likes": 40, "publishedAt": nowMs - 3600_000},
		{"kind": "video", "targetId": "v-cf", "title": "CF Match", "authorAccountId": "auth-2", "authorUid": 102, "authorFollowers": 4000, "partition": "anime", "subPartition": "anime-mmd", "tags": []string{"mmd"}, "views": 200, "likes": 25, "publishedAt": nowMs - 3600_000},
		{"kind": "video", "targetId": "v-badtag", "title": "Spoiler Video", "authorAccountId": "auth-3", "authorUid": 103, "authorFollowers": 6000, "partition": "anime", "tags": []string{"mmd", "spoiler"}, "views": 9000, "likes": 900, "publishedAt": nowMs - 1800_000},
		{"kind": "video", "targetId": "v-newbie", "title": "Newbie Gem", "authorAccountId": "auth-4", "authorUid": 104, "authorFollowers": 150, "partition": "anime", "tags": []string{"mmd"}, "views": 30, "likes": 5, "publishedAt": nowMs - 1800_000},
		{"kind": "video", "targetId": "v-adult", "title": "Mature Item", "authorAccountId": "auth-5", "authorUid": 105, "authorFollowers": 3000, "partition": "anime", "tags": []string{"mmd"}, "ageRating": "adult", "youthApproved": false, "views": 5000, "likes": 500, "publishedAt": nowMs - 1800_000},
	}
	for _, it := range seedItems {
		if res := env.do(http.MethodPost, "/api/v1/admin/discovery/items/upsert", it, nil); res.Code != http.StatusOK {
			t.Fatalf("upsert status=%d body=%s", res.Code, res.Body.String())
		}
	}

	// Peer likes v-seed and v-cf to build CF co-consumption signal.
	env.guard.principal = &access.Principal{AccountID: "peer-1", UID: 20}
	for _, tid := range []string{"v-seed", "v-cf"} {
		if res := env.do(http.MethodPost, "/api/v1/discovery/signals", map[string]any{"kind": "video", "targetId": tid, "signal": "like"}, nil); res.Code != http.StatusOK {
			t.Fatalf("signal status=%d", res.Code)
		}
	}

	// Viewer likes v-seed.
	env.guard.principal = &access.Principal{AccountID: "viewer-1", UID: 10}
	if res := env.do(http.MethodPost, "/api/v1/discovery/signals", map[string]any{"kind": "video", "targetId": "v-seed", "signal": "like"}, nil); res.Code != http.StatusOK {
		t.Fatalf("viewer signal status=%d", res.Code)
	}

	// Viewer submits real-time negative feedback blocking tag "spoiler" -> immediately evicts recall cache!
	fbRes := env.do(http.MethodPost, "/api/v1/discovery/feedback", map[string]any{
		"action": "block_tag",
		"tag":    "spoiler",
	}, nil)
	if fbRes.Code != http.StatusCreated {
		t.Fatalf("feedback status=%d body=%s", fbRes.Code, fbRes.Body.String())
	}
	var fbEnv struct {
		Data httpapi.NegativeFeedbackDTO `json:"data"`
	}
	_ = json.Unmarshal(fbRes.Body.Bytes(), &fbEnv)
	if fbEnv.Data.FeedbackID == "" {
		t.Fatal("missing feedbackId")
	}

	// First For-You fetch: must exclude v-badtag (blocked tag) and record exposures.
	fyRes := env.do(http.MethodGet, "/api/v1/discovery/for-you?limit=10", nil, nil)
	if fyRes.Code != http.StatusOK {
		t.Fatalf("for-you status=%d body=%s", fyRes.Code, fyRes.Body.String())
	}
	var fyEnv struct {
		Data []httpapi.ForYouEntryDTO `json:"data"`
	}
	_ = json.Unmarshal(fyRes.Body.Bytes(), &fyEnv)
	for _, it := range fyEnv.Data {
		if it.TargetID == "v-badtag" {
			t.Fatal("negative-feedback blocked tag item leaked into For-You feed")
		}
	}
	if len(fyEnv.Data) == 0 {
		t.Fatal("expected non-empty For-You feed")
	}

	// Second For-You fetch immediately after: exposure dedupe excludes items served on first fetch!
	fyRes2 := env.do(http.MethodGet, "/api/v1/discovery/for-you?limit=10", nil, nil)
	var fyEnv2 struct {
		Data []httpapi.ForYouEntryDTO `json:"data"`
	}
	_ = json.Unmarshal(fyRes2.Body.Bytes(), &fyEnv2)
	if len(fyEnv2.Data) != 0 {
		t.Fatalf("expected exposure deduplication on second fetch, got %d remaining", len(fyEnv2.Data))
	}

	// Youth mode compliance excludes v-adult.
	env.guard.principal = &access.Principal{AccountID: "youth-1", UID: 30, YouthMode: true}
	fyYouth := env.do(http.MethodGet, "/api/v1/discovery/for-you?limit=10", nil, nil)
	var fyYouthEnv struct {
		Data []httpapi.ForYouEntryDTO `json:"data"`
	}
	_ = json.Unmarshal(fyYouth.Body.Bytes(), &fyYouthEnv)
	for _, it := range fyYouthEnv.Data {
		if it.TargetID == "v-adult" {
			t.Fatal("adult item leaked under youth mode")
		}
	}

	// Related recall for viewer-1: respects negative feedback (excludes v-badtag).
	env.guard.principal = &access.Principal{AccountID: "viewer-1", UID: 10}
	relRes := env.do(http.MethodGet, "/api/v1/discovery/related/video/BVseed?limit=10", nil, nil)
	if relRes.Code != http.StatusOK {
		t.Fatalf("related status=%d body=%s", relRes.Code, relRes.Body.String())
	}
	var relEnv struct {
		Data httpapi.RelatedResponseDTO `json:"data"`
	}
	_ = json.Unmarshal(relRes.Body.Bytes(), &relEnv)
	if relEnv.Data.OptedOut || len(relEnv.Data.Items) == 0 {
		t.Fatalf("expected non-empty related items, got %+v", relEnv.Data)
	}
	for _, it := range relEnv.Data.Items {
		if it.TargetID == "v-badtag" {
			t.Fatal("blocked tag item leaked into related recall")
		}
	}

	// Enable noRelatedVideos preference -> returns empty list with optedOut=true!
	env.prefs.noRelated["viewer-1"] = true
	relOptOut := env.do(http.MethodGet, "/api/v1/discovery/related/video/BVseed?limit=10", nil, nil)
	_ = json.Unmarshal(relOptOut.Body.Bytes(), &relEnv)
	if !relEnv.Data.OptedOut || len(relEnv.Data.Items) != 0 {
		t.Fatalf("expected optedOut=true with empty items, got %+v", relEnv.Data)
	}

	// List & undo negative feedback.
	listFB := env.do(http.MethodGet, "/api/v1/me/discovery-feedback", nil, nil)
	if listFB.Code != http.StatusOK {
		t.Fatalf("list feedback status=%d", listFB.Code)
	}
	delFB := env.do(http.MethodDelete, "/api/v1/me/discovery-feedback/"+fbEnv.Data.FeedbackID, nil, nil)
	if delFB.Code != http.StatusNoContent {
		t.Fatalf("delete feedback status=%d", delFB.Code)
	}
	if len(env.cache.nss["discovery-recall"].deletes) < 2 {
		t.Fatalf("expected immediate recall cache eviction on feedback submit and delete")
	}
}

func TestRankingsSurgingNewbiesAndWeeklyPicksCRUD(t *testing.T) {
	env := newTestEnv(t)
	nowMs := env.now.UnixMilli()
	prevHourMs := ranking.TruncateHourUTC(nowMs) - int64(time.Hour/time.Millisecond)

	// Seed catalog items + prior hourly snapshot to test surging velocity.
	_, _ = env.store.UpsertItem(context.Background(), api.DiscoveryItem{
		ItemKey: "video:hot-1", Kind: api.KindVideo, TargetID: "hot-1", Title: "Surging Hit",
		AuthorAccountID: "a1", AuthorUID: 1, AuthorFollowers: 50000, Partition: "anime",
		Views: 2000, Likes: 300, Coins: 50, Favorites: 100, Status: api.ItemStatusActive,
		AgeRating: access.RatingAll, YouthApproved: true, PublishedAt: nowMs - 2*3600_000,
	})
	_, _ = env.store.UpsertItem(context.Background(), api.DiscoveryItem{
		ItemKey: "video:newbie-1", Kind: api.KindVideo, TargetID: "newbie-1", Title: "Fresh Creator",
		AuthorAccountID: "a2", AuthorUID: 2, AuthorFollowers: 80, Partition: "tech",
		Views: 50, Likes: 10, Status: api.ItemStatusActive,
		AgeRating: access.RatingAll, YouthApproved: true, PublishedAt: nowMs - 3600_000,
	})
	_ = env.store.UpsertHourlySnapshots(context.Background(), []api.HourlySnapshot{
		{ItemKey: "video:hot-1", Kind: api.KindVideo, TargetID: "hot-1", Partition: "anime", HourBucket: prevHourMs, Views: 1000, Likes: 100, Coins: 20, Favorites: 50},
	})

	// Run periodic heavy rankings worker.
	w := worker.RankingsWorker{Store: env.store, Clock: fixedClock{t: env.now}}
	if _, err := w.Run(context.Background(), nil); err != nil {
		t.Fatalf("worker Run: %v", err)
	}

	// GET /api/v1/rankings?board=daily
	rRes := env.do(http.MethodGet, "/api/v1/rankings?board=daily", nil, nil)
	if rRes.Code != http.StatusOK {
		t.Fatalf("rankings status=%d body=%s", rRes.Code, rRes.Body.String())
	}
	var rankEnv struct {
		Data []httpapi.RankingEntryDTO `json:"data"`
	}
	_ = json.Unmarshal(rRes.Body.Bytes(), &rankEnv)
	if len(rankEnv.Data) != 2 || rankEnv.Data[0].Item.TargetID != "hot-1" {
		t.Fatalf("unexpected daily rankings: %+v", rankEnv.Data)
	}

	// GET /api/v1/rankings?board=partition without partition param -> 422.
	if bad := env.do(http.MethodGet, "/api/v1/rankings?board=partition", nil, nil); bad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for partition board without partition, got %d", bad.Code)
	}

	// GET /api/v1/rankings/surging
	sRes := env.do(http.MethodGet, "/api/v1/rankings/surging?limit=10", nil, nil)
	if sRes.Code != http.StatusOK {
		t.Fatalf("surging status=%d body=%s", sRes.Code, sRes.Body.String())
	}
	var surgeEnv struct {
		Data []httpapi.SurgingEntryDTO `json:"data"`
	}
	_ = json.Unmarshal(sRes.Body.Bytes(), &surgeEnv)
	if len(surgeEnv.Data) == 0 || surgeEnv.Data[0].Item.TargetID != "hot-1" || surgeEnv.Data[0].DeltaViews != 1000 {
		t.Fatalf("unexpected surging chart: %+v", surgeEnv.Data)
	}

	// GET /api/v1/discovery/newbies -> only creator with <= coldStartMaxFollowers (1000).
	nRes := env.do(http.MethodGet, "/api/v1/discovery/newbies", nil, nil)
	if nRes.Code != http.StatusOK {
		t.Fatalf("newbies status=%d", nRes.Code)
	}
	var newbieEnv struct {
		Data []httpapi.DiscoveryItemDTO `json:"data"`
	}
	_ = json.Unmarshal(nRes.Body.Bytes(), &newbieEnv)
	if len(newbieEnv.Data) != 1 || newbieEnv.Data[0].TargetID != "newbie-1" {
		t.Fatalf("expected only newbie-1 in cold-start pool, got %+v", newbieEnv.Data)
	}

	// Weekly Picks CRUD.
	env.guard.principal = &access.Principal{AccountID: "editor-1", UID: 9}
	env.guard.perms["admin.discovery.curate"] = true

	wpCreate := env.do(http.MethodPost, "/api/v1/admin/discovery/weekly-picks", map[string]any{
		"issueNumber": 42,
		"title":       "Issue #42 Highlights",
		"subtitle":    "Curated picks of the week",
		"status":      "published",
		"items": []map[string]any{
			{"kind": "video", "targetId": "hot-1", "editorialBlurb": "Must-watch animation showcase", "badge": "Editor Choice"},
		},
	}, nil)
	if wpCreate.Code != http.StatusCreated {
		t.Fatalf("weekly pick create status=%d body=%s", wpCreate.Code, wpCreate.Body.String())
	}

	// Public GET list & single issue (with hydrated work!).
	env.guard.principal = nil
	wpList := env.do(http.MethodGet, "/api/v1/discovery/weekly-picks", nil, nil)
	if wpList.Code != http.StatusOK {
		t.Fatalf("weekly pick list status=%d", wpList.Code)
	}
	wpOne := env.do(http.MethodGet, "/api/v1/discovery/weekly-picks/42", nil, nil)
	if wpOne.Code != http.StatusOK {
		t.Fatalf("weekly pick get status=%d", wpOne.Code)
	}
	var issueEnv struct {
		Data httpapi.WeeklyPickIssueDTO `json:"data"`
	}
	_ = json.Unmarshal(wpOne.Body.Bytes(), &issueEnv)
	if issueEnv.Data.IssueNumber != 42 || len(issueEnv.Data.Items) != 1 || issueEnv.Data.Items[0].Item == nil || issueEnv.Data.Items[0].Item.Title != "Surging Hit" {
		t.Fatalf("unexpected weekly pick detail: %+v", issueEnv.Data)
	}

	// PATCH & DELETE as curator.
	env.guard.principal = &access.Principal{AccountID: "editor-1", UID: 9}
	if res := env.do(http.MethodPatch, "/api/v1/admin/discovery/weekly-picks/42", map[string]any{"title": "Issue #42 Updated"}, nil); res.Code != http.StatusOK {
		t.Fatalf("weekly pick patch status=%d", res.Code)
	}
	if res := env.do(http.MethodDelete, "/api/v1/admin/discovery/weekly-picks/42", nil, nil); res.Code != http.StatusNoContent {
		t.Fatalf("weekly pick delete status=%d", res.Code)
	}
}

func TestNearbyCheckInGeoHash9CellProximityAndCityCode(t *testing.T) {
	env := newTestEnv(t)

	// User 1 checks in at Harajuku (~1.36km from Shibuya).
	env.guard.principal = &access.Principal{AccountID: "u1", UID: 101}
	c1 := env.do(http.MethodPost, "/api/v1/discovery/nearby/check-in", map[string]any{
		"kind":      "moment",
		"targetId":  "m-harajuku",
		"title":     "Harajuku Meetup",
		"summary":   "Cosplay walk",
		"lat":       35.6702,
		"lng":       139.7027,
		"cityCode":  "JP-13",
		"placeName": "Harajuku",
	}, nil)
	if c1.Code != http.StatusCreated {
		t.Fatalf("check-in 1 status=%d body=%s", c1.Code, c1.Body.String())
	}
	var g1Env struct {
		Data httpapi.GeoItemDTO `json:"data"`
	}
	_ = json.Unmarshal(c1.Body.Bytes(), &g1Env)
	if len(g1Env.Data.GeoHash4) != 4 || len(g1Env.Data.GeoHash5) != 5 || len(g1Env.Data.GeoHash6) != 6 || len(g1Env.Data.GeoHash9) != 9 {
		t.Fatalf("expected auto-encoded geohashes 4/5/6/9, got %+v", g1Env.Data)
	}

	// User 2 checks in right at Shibuya (~0.0km from query origin) + User 3 blocked author checks in at Shibuya.
	env.guard.principal = &access.Principal{AccountID: "u2", UID: 102}
	if c2 := env.do(http.MethodPost, "/api/v1/discovery/nearby/check-in", map[string]any{
		"kind":      "activity",
		"targetId":  "a-shibuya",
		"title":     "Shibuya Live",
		"lat":       35.6580,
		"lng":       139.7016,
		"cityCode":  "JP-13",
		"placeName": "Shibuya Crossing",
	}, nil); c2.Code != http.StatusCreated {
		t.Fatalf("check-in 2 status=%d", c2.Code)
	}
	env.guard.principal = &access.Principal{AccountID: "u-blocked", UID: 103}
	if c3 := env.do(http.MethodPost, "/api/v1/discovery/nearby/check-in", map[string]any{
		"kind":      "moment",
		"targetId":  "m-blocked",
		"title":     "Blocked Post",
		"lat":       35.6580,
		"lng":       139.7016,
		"cityCode":  "JP-13",
		"placeName": "Shibuya",
	}, nil); c3.Code != http.StatusCreated {
		t.Fatalf("check-in 3 status=%d", c3.Code)
	}

	// Viewer queries nearby from Shibuya with u-blocked on blocklist -> returns [a-shibuya, m-harajuku] sorted by Haversine distance!
	env.guard.principal = &access.Principal{AccountID: "viewer-geo", UID: 500}
	env.policy.blockedAuthors["viewer-geo"] = []string{"u-blocked"}
	qRes := env.do(http.MethodGet, "/api/v1/discovery/nearby?lat=35.6580&lng=139.7016&precision=5", nil, nil)
	if qRes.Code != http.StatusOK {
		t.Fatalf("nearby query status=%d body=%s", qRes.Code, qRes.Body.String())
	}
	var nearEnv struct {
		Data []httpapi.GeoItemDTO `json:"data"`
	}
	_ = json.Unmarshal(qRes.Body.Bytes(), &nearEnv)
	if len(nearEnv.Data) != 2 {
		t.Fatalf("expected 2 non-blocked nearby items, got %d: %+v", len(nearEnv.Data), nearEnv.Data)
	}
	if nearEnv.Data[0].TargetID != "a-shibuya" || nearEnv.Data[1].TargetID != "m-harajuku" {
		t.Fatalf("unexpected proximity order: %s, %s", nearEnv.Data[0].TargetID, nearEnv.Data[1].TargetID)
	}
	if nearEnv.Data[0].DistanceKM == nil || nearEnv.Data[1].DistanceKM == nil || *nearEnv.Data[0].DistanceKM >= *nearEnv.Data[1].DistanceKM {
		t.Fatalf("invalid Haversine distances: %v vs %v", nearEnv.Data[0].DistanceKM, nearEnv.Data[1].DistanceKM)
	}

	// CityCode query without lat/lng returns same city items without distanceKm.
	cityRes := env.do(http.MethodGet, "/api/v1/discovery/nearby?cityCode=JP-13", nil, nil)
	if cityRes.Code != http.StatusOK {
		t.Fatalf("cityCode query status=%d", cityRes.Code)
	}
	var cityEnv struct {
		Data []httpapi.GeoItemDTO `json:"data"`
	}
	_ = json.Unmarshal(cityRes.Body.Bytes(), &cityEnv)
	if len(cityEnv.Data) != 2 || cityEnv.Data[0].DistanceKM != nil {
		t.Fatalf("unexpected cityCode result: %+v", cityEnv.Data)
	}

	// Missing both coords and cityCode -> 422.
	if bad := env.do(http.MethodGet, "/api/v1/discovery/nearby?precision="+strconv.Itoa(5), nil, nil); bad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 without coords/cityCode, got %d", bad.Code)
	}
}

func TestRankingsSurgingAndWeeklyPicksCDNCacheIsolationAndBlocklist(t *testing.T) {
	env := newTestEnv(t)
	nowMs := env.now.UnixMilli()
	prevHourMs := ranking.TruncateHourUTC(nowMs) - int64(time.Hour/time.Millisecond)

	_, _ = env.store.UpsertItem(context.Background(), api.DiscoveryItem{
		ItemKey: "video:clean-1", Kind: api.KindVideo, TargetID: "clean-1", Title: "Safe Anime",
		AuthorAccountID: "author-safe", AuthorUID: 10, Partition: "anime",
		Views: 2000, Likes: 200, Status: api.ItemStatusActive,
		AgeRating: access.RatingAll, YouthApproved: true, PublishedAt: nowMs - 3600_000,
	})
	_, _ = env.store.UpsertItem(context.Background(), api.DiscoveryItem{
		ItemKey: "video:blocked-1", Kind: api.KindVideo, TargetID: "blocked-1", Title: "Blocked Creator Work",
		AuthorAccountID: "author-blocked", AuthorUID: 11, Partition: "anime",
		Views: 5000, Likes: 500, Status: api.ItemStatusActive,
		AgeRating: access.RatingAdult, YouthApproved: false, PublishedAt: nowMs - 3600_000,
	})
	_ = env.store.UpsertHourlySnapshots(context.Background(), []api.HourlySnapshot{
		{ItemKey: "video:clean-1", Kind: api.KindVideo, TargetID: "clean-1", Partition: "anime", HourBucket: prevHourMs, Views: 500},
		{ItemKey: "video:blocked-1", Kind: api.KindVideo, TargetID: "blocked-1", Partition: "anime", HourBucket: prevHourMs, Views: 500},
	})
	w := worker.RankingsWorker{Store: env.store, Clock: fixedClock{t: env.now}}
	if _, err := w.Run(context.Background(), nil); err != nil {
		t.Fatalf("worker Run: %v", err)
	}

	env.guard.principal = &access.Principal{AccountID: "editor-1", UID: 1}
	env.guard.perms["admin.discovery.curate"] = true
	if res := env.do(http.MethodPost, "/api/v1/admin/discovery/weekly-picks", map[string]any{
		"issueNumber": 7,
		"title":       "Issue #7",
		"status":      "published",
		"items": []map[string]any{
			{"kind": "video", "targetId": "clean-1", "editorialBlurb": "Safe pick"},
			{"kind": "video", "targetId": "blocked-1", "editorialBlurb": "Adult/blocked pick"},
		},
	}, nil); res.Code != http.StatusCreated {
		t.Fatalf("create weekly pick: %d", res.Code)
	}

	assertVaryAuth := func(t *testing.T, h http.Header) {
		t.Helper()
		vary := strings.ToLower(strings.Join(h.Values("Vary"), ", "))
		if !strings.Contains(vary, "cookie") || !strings.Contains(vary, "authorization") {
			t.Fatalf("expected Vary to include Cookie and Authorization, got %q", vary)
		}
	}

	// 1. Pure anonymous public requests: Cache-Control: public + Vary: Cookie, Authorization.
	env.guard.principal = nil
	for _, tc := range []struct {
		path   string
		wantCC string
	}{
		{"/api/v1/rankings?board=daily", "public, max-age=60"},
		{"/api/v1/rankings/surging?limit=10", "public, max-age=30"},
		{"/api/v1/discovery/weekly-picks", "public, max-age=60"},
		{"/api/v1/discovery/weekly-picks/7", "public, max-age=60"},
	} {
		res := env.do(http.MethodGet, tc.path, nil, nil)
		if res.Code != http.StatusOK {
			t.Fatalf("%s anonymous status=%d", tc.path, res.Code)
		}
		if got := res.Header().Get("Cache-Control"); got != tc.wantCC {
			t.Fatalf("%s anonymous Cache-Control=%q, want %q", tc.path, got, tc.wantCC)
		}
		assertVaryAuth(t, res.Header())
	}

	// 2. Anonymous request carrying Cookie header: MUST downgrade to private, no-store.
	cookieRes := env.do(http.MethodGet, "/api/v1/rankings?board=daily", nil, map[string]string{"Cookie": "dokidoki_youth=1"})
	if got := cookieRes.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("cookie request Cache-Control=%q, want private, no-store", got)
	}
	assertVaryAuth(t, cookieRes.Header())

	// 3. Authenticated viewer with personal author blocklist: private, no-store + blocked author filtered!
	env.guard.principal = &access.Principal{AccountID: "viewer-block", UID: 50}
	env.policy.blockedAuthors["viewer-block"] = []string{"author-blocked"}

	for _, path := range []string{
		"/api/v1/rankings?board=daily",
		"/api/v1/rankings/surging?limit=10",
		"/api/v1/discovery/weekly-picks/7",
	} {
		res := env.do(http.MethodGet, path, nil, nil)
		if res.Code != http.StatusOK {
			t.Fatalf("%s authenticated status=%d", path, res.Code)
		}
		if got := res.Header().Get("Cache-Control"); got != "private, no-store" {
			t.Fatalf("%s authenticated Cache-Control=%q, want private, no-store", path, got)
		}
		assertVaryAuth(t, res.Header())
		if strings.Contains(res.Body.String(), "blocked-1") {
			t.Fatalf("%s leaked blocked author item into personalized response: %s", path, res.Body.String())
		}
	}

	// 4. YouthMode viewer: private, no-store + adult item excluded from rankings, surging, and weekly pick!
	env.guard.principal = &access.Principal{AccountID: "viewer-youth", UID: 51, YouthMode: true}
	for _, path := range []string{
		"/api/v1/rankings?board=daily",
		"/api/v1/rankings/surging?limit=10",
		"/api/v1/discovery/weekly-picks/7",
	} {
		res := env.do(http.MethodGet, path, nil, nil)
		if res.Code != http.StatusOK {
			t.Fatalf("%s youth status=%d", path, res.Code)
		}
		if got := res.Header().Get("Cache-Control"); got != "private, no-store" {
			t.Fatalf("%s youth Cache-Control=%q, want private, no-store", path, got)
		}
		if strings.Contains(res.Body.String(), "blocked-1") {
			t.Fatalf("%s leaked adult item under YouthMode: %s", path, res.Body.String())
		}
	}
}
