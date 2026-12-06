package httpapi

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/internal/hashtag"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/internal/hotscore"
)

type memTopicStore struct {
	mu           sync.Mutex
	seq          int
	runtimeCfg   runtimecfg.Reader
	topics       map[string]api.Topic
	byNorm       map[string]string
	events       map[string]api.TimelineEvent
	links        map[string]api.TopicWorkLink // key: topicId|workKind|workId
	ownedCovers  map[string]string            // assetKey -> ownerAccountID (optional ownership check)
	trendingLoad int
}

func newMemTopicStore(cfg runtimecfg.Reader) *memTopicStore {
	return &memTopicStore{
		runtimeCfg:  cfg,
		topics:      map[string]api.Topic{},
		byNorm:      map[string]string{},
		events:      map[string]api.TimelineEvent{},
		links:       map[string]api.TopicWorkLink{},
		ownedCovers: map[string]string{},
	}
}

func (m *memTopicStore) nextID(prefix string) string {
	m.seq++
	return fmt.Sprintf("%s-%04d", prefix, m.seq)
}

func (m *memTopicStore) resolveLocked(ref string) (api.Topic, bool) {
	raw := strings.TrimSpace(ref)
	if t, ok := m.topics[raw]; ok {
		return cloneTopic(t), true
	}
	if _, normKey, ok := hashtag.NormalizeName(raw); ok {
		if id, found := m.byNorm[normKey]; found {
			return cloneTopic(m.topics[id]), true
		}
	}
	if id, found := m.byNorm[strings.ToLower(raw)]; found {
		return cloneTopic(m.topics[id]), true
	}
	return api.Topic{}, false
}

func cloneTopic(t api.Topic) api.Topic {
	t.Hosts = slices.Clone(t.Hosts)
	t.PinnedWorks = slices.Clone(t.PinnedWorks)
	return t
}

func (m *memTopicStore) checkCoverOwnerLocked(actor, cover string) error {
	if cover == "" || len(m.ownedCovers) == 0 {
		return nil
	}
	if owner, known := m.ownedCovers[cover]; known && owner != actor {
		return api.ErrAssetOwnershipMismatch
	}
	return nil
}

func (m *memTopicStore) EnsureTopic(_ context.Context, in api.EnsureTopicInput) (api.Topic, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	name, normKey, ok := hashtag.NormalizeName(in.Name)
	if !ok {
		return api.Topic{}, false, api.ErrInvalidTopicName
	}
	if in.NormalizedName != "" {
		normKey = strings.ToLower(strings.TrimSpace(in.NormalizedName))
	}
	if id, exists := m.byNorm[normKey]; exists {
		return cloneTopic(m.topics[id]), false, nil
	}
	if err := m.checkCoverOwnerLocked(in.CreatorAccountID, in.Cover); err != nil {
		return api.Topic{}, false, err
	}
	id := m.nextID("topic")
	now := in.Now
	if now <= 0 {
		now = 1700000000000
	}
	t := api.Topic{
		TopicID:          id,
		Name:             name,
		NormalizedName:   normKey,
		Summary:          strings.TrimSpace(in.Summary),
		Cover:            strings.TrimSpace(in.Cover),
		Category:         strings.ToLower(strings.TrimSpace(in.Category)),
		Status:           api.TopicStatusActive,
		Hosts:            []api.TopicHost{},
		PinnedWorks:      []api.PinnedWorkRef{},
		CreatorAccountID: in.CreatorAccountID,
		CreatorUID:       in.CreatorUID,
		LastActivityAt:   now,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	m.topics[id] = t
	m.byNorm[normKey] = id
	return cloneTopic(t), true, nil
}

func (m *memTopicStore) EnsureTopics(ctx context.Context, rawNames []string, creatorAccountID string, creatorUID int64) (api.EnsureResult, error) {
	cfg := config.Load(ctx, m.runtimeCfg)
	parsed := hashtag.NormalizeBatch(rawNames, cfg.MaxTopicsPerWork)
	refs := make([]api.TopicRef, 0, len(parsed))
	for _, p := range parsed {
		t, created, err := m.EnsureTopic(ctx, api.EnsureTopicInput{
			Name:             p.Name,
			NormalizedName:   p.NormalizedName,
			CreatorAccountID: creatorAccountID,
			CreatorUID:       creatorUID,
		})
		if err != nil {
			return api.EnsureResult{}, err
		}
		refs = append(refs, api.TopicRef{
			TopicID:        t.TopicID,
			Name:           t.Name,
			NormalizedName: t.NormalizedName,
			Created:        created,
		})
	}
	return api.EnsureResult{Topics: refs}, nil
}

func (m *memTopicStore) ExtractAndEnsure(ctx context.Context, text string, creatorAccountID string, creatorUID int64) (api.EnsureResult, error) {
	cfg := config.Load(ctx, m.runtimeCfg)
	parsed := hashtag.ExtractLimit(text, cfg.MaxTopicsPerWork)
	names := make([]string, len(parsed))
	for i, p := range parsed {
		names[i] = p.Name
	}
	return m.EnsureTopics(ctx, names, creatorAccountID, creatorUID)
}

func (m *memTopicStore) EnsureAndLinkWork(ctx context.Context, rawNames []string, workKind, workID, authorAccountID string, authorUID int64, engagement int64, publishedAt int64) (api.EnsureResult, error) {
	cfg := config.Load(ctx, m.runtimeCfg)
	parsed := hashtag.NormalizeBatch(rawNames, cfg.MaxTopicsPerWork)
	refs := make([]api.TopicRef, 0, len(parsed))
	linked := 0
	for _, p := range parsed {
		t, created, err := m.EnsureTopic(ctx, api.EnsureTopicInput{
			Name:             p.Name,
			NormalizedName:   p.NormalizedName,
			CreatorAccountID: authorAccountID,
			CreatorUID:       authorUID,
			Now:              publishedAt,
		})
		if err != nil {
			return api.EnsureResult{}, err
		}
		refs = append(refs, api.TopicRef{
			TopicID:        t.TopicID,
			Name:           t.Name,
			NormalizedName: t.NormalizedName,
			Created:        created,
		})
		if workKind == "" || workID == "" || t.Status != api.TopicStatusActive || t.Locked {
			continue
		}
		if _, err := m.AttachWork(ctx, api.AttachWorkInput{
			TopicID:         t.TopicID,
			WorkKind:        workKind,
			WorkID:          workID,
			AuthorAccountID: authorAccountID,
			AuthorUID:       authorUID,
			Engagement:      engagement,
			PublishedAt:     publishedAt,
			HotGravity:      cfg.HotGravity,
			AllowLocked:     false,
			Now:             publishedAt,
		}); err == nil {
			linked++
		}
	}
	return api.EnsureResult{Topics: refs, LinkedCount: linked}, nil
}

func (m *memTopicStore) GetTopic(_ context.Context, topicRef string) (api.Topic, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.resolveLocked(topicRef)
	if !ok {
		return api.Topic{}, api.ErrTopicNotFound
	}
	return t, nil
}

func (m *memTopicStore) ListTopics(_ context.Context, q api.ListTopicsQuery) ([]api.Topic, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	kw := strings.ToLower(strings.TrimSpace(q.Query))
	if disp, _, ok := hashtag.NormalizeName(q.Query); ok {
		kw = strings.ToLower(disp)
	}
	cat := strings.ToLower(strings.TrimSpace(q.Category))
	var rows []api.Topic
	for _, t := range m.topics {
		if t.Status != api.TopicStatusActive {
			continue
		}
		if cat != "" && t.Category != cat {
			continue
		}
		if kw != "" && !strings.Contains(strings.ToLower(t.Name+" "+t.NormalizedName+" "+t.Summary), kw) {
			continue
		}
		rows = append(rows, cloneTopic(t))
	}
	slices.SortFunc(rows, func(a, b api.Topic) int {
		switch q.Sort {
		case api.TopicSortWorks:
			if c := cmp.Compare(b.WorkCount, a.WorkCount); c != 0 {
				return c
			}
			return cmp.Compare(b.HotScore, a.HotScore)
		case api.TopicSortLatest:
			return cmp.Compare(b.CreatedAt, a.CreatedAt)
		default:
			if c := cmp.Compare(b.HotScore, a.HotScore); c != 0 {
				return c
			}
			return cmp.Compare(b.WorkCount, a.WorkCount)
		}
	})
	total := int64(len(rows))
	start := (max(1, q.Page) - 1) * max(1, q.PageSize)
	if start >= len(rows) {
		return []api.Topic{}, total, nil
	}
	end := min(len(rows), start+max(1, q.PageSize))
	return rows[start:end], total, nil
}

func (m *memTopicStore) UpdateTopic(_ context.Context, in api.UpdateTopicInput) (api.Topic, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.resolveLocked(in.TopicID)
	if !ok {
		return api.Topic{}, api.ErrTopicNotFound
	}
	if in.Cover != nil && *in.Cover != t.Cover {
		if err := m.checkCoverOwnerLocked(in.ActorAccountID, *in.Cover); err != nil {
			return api.Topic{}, err
		}
		t.Cover = *in.Cover
	}
	if in.Summary != nil {
		t.Summary = *in.Summary
	}
	if in.Category != nil {
		t.Category = *in.Category
	}
	if in.PinnedWorksSet {
		t.PinnedWorks = slices.Clone(in.PinnedWorks)
	}
	if in.Locked != nil {
		t.Locked = *in.Locked
	}
	if in.Status != nil {
		t.Status = *in.Status
	}
	t.UpdatedAt = in.Now
	m.topics[t.TopicID] = t
	return cloneTopic(t), nil
}

func (m *memTopicStore) ListTrendingTopics(_ context.Context, category string, limit int) ([]api.Topic, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.trendingLoad++
	cat := strings.ToLower(strings.TrimSpace(category))
	var rows []api.Topic
	for _, t := range m.topics {
		if t.Status != api.TopicStatusActive {
			continue
		}
		if cat != "" && t.Category != cat {
			continue
		}
		rows = append(rows, cloneTopic(t))
	}
	slices.SortFunc(rows, func(a, b api.Topic) int {
		if c := cmp.Compare(b.HotScore, a.HotScore); c != 0 {
			return c
		}
		if c := cmp.Compare(b.WorkCount, a.WorkCount); c != 0 {
			return c
		}
		return cmp.Compare(b.CreatedAt, a.CreatedAt)
	})
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return rows, nil
}

func (m *memTopicStore) AssignHost(_ context.Context, in api.AssignHostInput) (api.Topic, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.resolveLocked(in.TopicID)
	if !ok {
		return api.Topic{}, false, api.ErrTopicNotFound
	}
	for _, h := range t.Hosts {
		if h.UID == in.UID || h.AccountID == in.AccountID {
			return cloneTopic(t), false, nil
		}
	}
	if in.MaxHosts > 0 && len(t.Hosts) >= in.MaxHosts {
		return api.Topic{}, false, api.ErrHostLimitReached
	}
	t.Hosts = append(t.Hosts, api.TopicHost{
		AccountID:           in.AccountID,
		UID:                 in.UID,
		AssignedByAccountID: in.AssignedByAccountID,
		AssignedAt:          in.Now,
	})
	t.UpdatedAt = in.Now
	m.topics[t.TopicID] = t
	return cloneTopic(t), true, nil
}

func (m *memTopicStore) RevokeHost(_ context.Context, topicID string, uid int64, now int64) (api.Topic, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.resolveLocked(topicID)
	if !ok {
		return api.Topic{}, api.ErrTopicNotFound
	}
	next := make([]api.TopicHost, 0, len(t.Hosts))
	removed := false
	for _, h := range t.Hosts {
		if h.UID == uid {
			removed = true
			continue
		}
		next = append(next, h)
	}
	if !removed {
		return api.Topic{}, api.ErrHostNotFound
	}
	t.Hosts = next
	t.UpdatedAt = now
	m.topics[t.TopicID] = t
	return cloneTopic(t), nil
}

func (m *memTopicStore) ListTimelineEvents(_ context.Context, q api.ListTimelineQuery) ([]api.TimelineEvent, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []api.TimelineEvent
	for _, ev := range m.events {
		if ev.TopicID != q.TopicID {
			continue
		}
		if q.StageTag != "" && ev.StageTag != q.StageTag {
			continue
		}
		rows = append(rows, ev)
	}
	slices.SortFunc(rows, func(a, b api.TimelineEvent) int {
		var c int
		if q.Order == api.TimelineOrderAsc {
			c = cmp.Compare(a.OccurredAt, b.OccurredAt)
		} else {
			c = cmp.Compare(b.OccurredAt, a.OccurredAt)
		}
		if c != 0 {
			return c
		}
		return cmp.Compare(a.SortOrder, b.SortOrder)
	})
	total := int64(len(rows))
	start := (max(1, q.Page) - 1) * max(1, q.PageSize)
	if start >= len(rows) {
		return []api.TimelineEvent{}, total, nil
	}
	end := min(len(rows), start+max(1, q.PageSize))
	return rows[start:end], total, nil
}

func (m *memTopicStore) CreateTimelineEvent(_ context.Context, in api.CreateTimelineEventInput) (api.TimelineEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.resolveLocked(in.TopicID)
	if !ok {
		return api.TimelineEvent{}, api.ErrTopicNotFound
	}
	if in.MaxEvents > 0 {
		var cnt int
		for _, ev := range m.events {
			if ev.TopicID == t.TopicID {
				cnt++
			}
		}
		if cnt >= in.MaxEvents {
			return api.TimelineEvent{}, api.ErrTimelineLimitReached
		}
	}
	ev := api.TimelineEvent{
		EventID:         m.nextID("ev"),
		TopicID:         t.TopicID,
		Title:           in.Title,
		Summary:         in.Summary,
		OccurredAt:      in.OccurredAt,
		SortOrder:       in.SortOrder,
		StageTag:        in.StageTag,
		LinkedWorkKind:  in.LinkedWorkKind,
		LinkedWorkID:    in.LinkedWorkID,
		SourceURL:       in.SourceURL,
		AuthorAccountID: in.AuthorAccountID,
		AuthorUID:       in.AuthorUID,
		CreatedAt:       in.Now,
		UpdatedAt:       in.Now,
	}
	m.events[ev.EventID] = ev
	t.TimelineCount++
	t.UpdatedAt = in.Now
	m.topics[t.TopicID] = t
	return ev, nil
}

func (m *memTopicStore) UpdateTimelineEvent(_ context.Context, in api.UpdateTimelineEventInput) (api.TimelineEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ev, ok := m.events[in.EventID]
	if !ok || ev.TopicID != in.TopicID {
		return api.TimelineEvent{}, api.ErrTimelineEventNotFound
	}
	if in.Title != nil {
		ev.Title = *in.Title
	}
	if in.Summary != nil {
		ev.Summary = *in.Summary
	}
	if in.OccurredAt != nil {
		ev.OccurredAt = *in.OccurredAt
	}
	if in.SortOrder != nil {
		ev.SortOrder = *in.SortOrder
	}
	if in.StageTag != nil {
		ev.StageTag = *in.StageTag
	}
	if in.LinkedWorkKind != nil {
		ev.LinkedWorkKind = *in.LinkedWorkKind
	}
	if in.LinkedWorkID != nil {
		ev.LinkedWorkID = *in.LinkedWorkID
	}
	if in.SourceURL != nil {
		ev.SourceURL = *in.SourceURL
	}
	ev.UpdatedAt = in.Now
	m.events[ev.EventID] = ev
	return ev, nil
}

func (m *memTopicStore) DeleteTimelineEvent(_ context.Context, topicID, eventID string, now int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ev, ok := m.events[eventID]
	if !ok || ev.TopicID != topicID {
		return api.ErrTimelineEventNotFound
	}
	delete(m.events, eventID)
	if t, found := m.topics[topicID]; found {
		if t.TimelineCount > 0 {
			t.TimelineCount--
		}
		t.UpdatedAt = now
		m.topics[topicID] = t
	}
	return nil
}

func (m *memTopicStore) AttachWork(_ context.Context, in api.AttachWorkInput) (api.AttachWorkOutcome, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.resolveLocked(in.TopicID)
	if !ok {
		return api.AttachWorkOutcome{}, api.ErrTopicNotFound
	}
	if t.Status != api.TopicStatusActive {
		return api.AttachWorkOutcome{}, api.ErrTopicArchived
	}
	if t.Locked && !in.AllowLocked {
		return api.AttachWorkOutcome{}, api.ErrTopicLocked
	}
	now := in.Now
	if now <= 0 {
		now = 1700000000000
	}
	publishedAt := in.PublishedAt
	if publishedAt <= 0 {
		publishedAt = now
	}
	g := hotscore.ClampGravity(in.HotGravity)
	linkScore := hotscore.WorkScore(in.Engagement, publishedAt, now, g)
	key := t.TopicID + "|" + in.WorkKind + "|" + in.WorkID

	existing, exists := m.links[key]
	created := !exists
	if created {
		existing = api.TopicWorkLink{
			TopicID:         t.TopicID,
			WorkKind:        in.WorkKind,
			WorkID:          in.WorkID,
			AuthorAccountID: in.AuthorAccountID,
			AuthorUID:       in.AuthorUID,
			Engagement:      max(0, in.Engagement),
			HotScore:        linkScore,
			PublishedAt:     publishedAt,
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		t.WorkCount++
	} else {
		existing.Engagement = max(0, in.Engagement)
		existing.HotScore = linkScore
		existing.PublishedAt = publishedAt
		existing.UpdatedAt = now
		if in.AuthorAccountID != "" {
			existing.AuthorAccountID = in.AuthorAccountID
		}
		if in.AuthorUID > 0 {
			existing.AuthorUID = in.AuthorUID
		}
	}
	m.links[key] = existing

	var signals []hotscore.LinkSignal
	for _, l := range m.links {
		if l.TopicID == t.TopicID {
			signals = append(signals, hotscore.LinkSignal{
				Engagement:  l.Engagement,
				PublishedAt: l.PublishedAt,
			})
		}
	}
	t.LastActivityAt = max(t.LastActivityAt, now)
	t.HotScore = hotscore.TopicScore(t.WorkCount, signals, t.LastActivityAt, now, g)
	t.UpdatedAt = now
	m.topics[t.TopicID] = t

	return api.AttachWorkOutcome{
		Link:          existing,
		TopicHotScore: t.HotScore,
		TopicWorks:    t.WorkCount,
		Created:       created,
	}, nil
}

func (m *memTopicStore) ListTopicWorks(_ context.Context, q api.ListTopicWorksQuery) ([]api.TopicWorkLink, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []api.TopicWorkLink
	for _, l := range m.links {
		if l.TopicID != q.TopicID {
			continue
		}
		if q.WorkKind != "" && l.WorkKind != q.WorkKind {
			continue
		}
		rows = append(rows, l)
	}
	slices.SortFunc(rows, func(a, b api.TopicWorkLink) int {
		if q.Sort == api.WorkSortLatest {
			if c := cmp.Compare(b.CreatedAt, a.CreatedAt); c != 0 {
				return c
			}
			return cmp.Compare(b.WorkID, a.WorkID)
		}
		if c := cmp.Compare(b.HotScore, a.HotScore); c != 0 {
			return c
		}
		return cmp.Compare(b.CreatedAt, a.CreatedAt)
	})
	total := int64(len(rows))
	start := (max(1, q.Page) - 1) * max(1, q.PageSize)
	if start >= len(rows) {
		return []api.TopicWorkLink{}, total, nil
	}
	end := min(len(rows), start+max(1, q.PageSize))
	return rows[start:end], total, nil
}

func (m *memTopicStore) SearchLocalTopics(_ context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	kw := strings.ToLower(strings.TrimSpace(q.Keyword))
	var out []content.SearchItem
	for _, t := range m.topics {
		if t.Status != api.TopicStatusActive {
			continue
		}
		if kw != "" && !strings.Contains(strings.ToLower(t.Name+" "+t.Summary), kw) {
			continue
		}
		out = append(out, content.SearchItem{
			Kind:            "topic",
			ID:              t.TopicID,
			Title:           t.Name,
			Snippet:         t.Summary,
			CoverURL:        t.Cover,
			AuthorAccountID: t.CreatorAccountID,
			AuthorUID:       t.CreatorUID,
			Partition:       t.Category,
			PublishedAt:     t.CreatedAt,
			Score:           t.HotScore,
		})
	}
	return out, nil
}
