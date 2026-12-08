package store

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/internal/hashtag"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/internal/hotscore"
)

const hotScoreSampleLimit = 100

// AssetReferences structurally matches assets.references@1 without cross-leaf Go imports.
type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}

// TopicStore implements api.Store and api.Ensurer over the three datastore collections
// owned by domains.topics.
type TopicStore struct {
	Store      datastore.Store
	Clock      clock.Source
	Random     io.Reader
	RuntimeCfg runtimecfg.Reader
	References AssetReferences
}

func (s *TopicStore) ds() (datastore.Store, error) {
	if s == nil || s.Store == nil {
		return nil, errors.New("topics datastore unavailable")
	}
	return s.Store, nil
}

func (s *TopicStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s != nil && s.Store != nil {
		return s.Store.WithinTx(ctx, fn)
	}
	return fn(ctx)
}

func (s *TopicStore) detachTx(ctx context.Context) context.Context {
	if s != nil && s.Store != nil {
		return s.Store.DetachTx(ctx)
	}
	return ctx
}

func (s *TopicStore) nowMillis(explicit int64) int64 {
	if explicit > 0 {
		return explicit
	}
	return clock.Now(s.Clock).UTC().UnixMilli()
}

func (s *TopicStore) newUUID(nowMillis int64) (string, error) {
	return entropy.UUIDv7At(entropy.Reader(s.Random), time.UnixMilli(nowMillis))
}

func mapAssetRefError(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(strings.ToLower(err.Error()), "ownership mismatch") {
		return api.ErrAssetOwnershipMismatch
	}
	return err
}

func (s *TopicStore) syncTopicCover(ctx context.Context, owner, topicID, oldCover, newCover string) error {
	if s.References == nil || newCover == oldCover {
		return nil
	}
	extCtx := s.detachTx(ctx)
	entity := "topic/" + topicID
	if newCover != "" {
		if err := s.References.Attach(extCtx, owner, api.PurposeTopicCover, entity, "cover", newCover); err != nil {
			return mapAssetRefError(err)
		}
		return nil
	}
	if oldCover != "" {
		if err := s.References.Detach(extCtx, owner, api.PurposeTopicCover, entity, "cover"); err != nil {
			return mapAssetRefError(err)
		}
	}
	return nil
}

func (s *TopicStore) findTopicDoc(ctx context.Context, ds datastore.Store, topicRef string) (topicDoc, error) {
	raw := strings.TrimSpace(topicRef)
	if raw == "" {
		return topicDoc{}, api.ErrTopicNotFound
	}
	norm := strings.ToLower(raw)
	if _, normKey, ok := hashtag.NormalizeName(raw); ok {
		norm = normKey
	}
	var doc topicDoc
	err := ds.Collection(topicsCollection).FindOne(ctx, datastore.Or(
		datastore.Eq("topicId", raw),
		datastore.Eq("normalizedName", norm),
	), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return topicDoc{}, api.ErrTopicNotFound
	}
	if err != nil {
		return topicDoc{}, err
	}
	return doc, nil
}

// EnsureTopic idempotently creates or returns an existing topic by NormalizedName.
func (s *TopicStore) EnsureTopic(ctx context.Context, in api.EnsureTopicInput) (api.Topic, bool, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Topic{}, false, err
	}
	name, normKey, ok := hashtag.NormalizeName(in.Name)
	if !ok {
		return api.Topic{}, false, api.ErrInvalidTopicName
	}
	if in.NormalizedName != "" {
		normKey = strings.ToLower(strings.TrimSpace(in.NormalizedName))
	}

	var existing topicDoc
	findErr := ds.Collection(topicsCollection).FindOne(ctx, datastore.Eq("normalizedName", normKey), datastore.FindOneOptions{}, &existing)
	if findErr == nil {
		return fromTopicDoc(existing), false, nil
	}
	if !errors.Is(findErr, datastore.ErrNotFound) {
		return api.Topic{}, false, findErr
	}

	now := s.nowMillis(in.Now)
	topicID, err := s.newUUID(now)
	if err != nil {
		return api.Topic{}, false, err
	}
	topic := api.Topic{
		TopicID:          topicID,
		Name:             name,
		NormalizedName:   normKey,
		Summary:          strings.TrimSpace(in.Summary),
		Cover:            strings.TrimSpace(in.Cover),
		Category:         strings.ToLower(strings.TrimSpace(in.Category)),
		Status:           api.TopicStatusActive,
		Locked:           false,
		Hosts:            []api.TopicHost{},
		PinnedWorks:      []api.PinnedWorkRef{},
		CreatorAccountID: in.CreatorAccountID,
		CreatorUID:       in.CreatorUID,
		WorkCount:        0,
		TimelineCount:    0,
		ViewCount:        0,
		HotScore:         0,
		LastActivityAt:   now,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	if err := ds.Collection(topicsCollection).InsertOne(ctx, toTopicDoc(topic)); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			var raced topicDoc
			if rErr := ds.Collection(topicsCollection).FindOne(ctx, datastore.Eq("normalizedName", normKey), datastore.FindOneOptions{}, &raced); rErr == nil {
				return fromTopicDoc(raced), false, nil
			}
		}
		return api.Topic{}, false, err
	}
	if err := s.syncTopicCover(ctx, in.CreatorAccountID, topicID, "", topic.Cover); err != nil {
		_, _ = ds.Collection(topicsCollection).DeleteOne(s.detachTx(context.WithoutCancel(ctx)), datastore.Eq("topicId", topicID))
		return api.Topic{}, false, err
	}
	return topic, true, nil
}

// EnsureTopics implements topics.ensure@1 for batch idempotent topic auto-creation.
func (s *TopicStore) EnsureTopics(ctx context.Context, rawNames []string, creatorAccountID string, creatorUID int64) (api.EnsureResult, error) {
	cfg := config.Load(ctx, s.RuntimeCfg)
	parsed := hashtag.NormalizeBatch(rawNames, cfg.MaxTopicsPerWork)
	if len(parsed) == 0 {
		return api.EnsureResult{Topics: []api.TopicRef{}}, nil
	}
	now := s.nowMillis(0)
	refs := make([]api.TopicRef, 0, len(parsed))
	for _, p := range parsed {
		t, created, err := s.EnsureTopic(ctx, api.EnsureTopicInput{
			Name:             p.Name,
			NormalizedName:   p.NormalizedName,
			CreatorAccountID: creatorAccountID,
			CreatorUID:       creatorUID,
			Now:              now,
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

// ExtractAndEnsure extracts #TopicName# tags from free-form text and idempotently ensures each entity.
func (s *TopicStore) ExtractAndEnsure(ctx context.Context, text string, creatorAccountID string, creatorUID int64) (api.EnsureResult, error) {
	cfg := config.Load(ctx, s.RuntimeCfg)
	parsed := hashtag.ExtractLimit(text, cfg.MaxTopicsPerWork)
	if len(parsed) == 0 {
		return api.EnsureResult{Topics: []api.TopicRef{}}, nil
	}
	names := make([]string, len(parsed))
	for i, p := range parsed {
		names[i] = p.Name
	}
	return s.EnsureTopics(ctx, names, creatorAccountID, creatorUID)
}

// EnsureAndLinkWork idempotently ensures #Topic# entities and attaches a published work to active unlocked topics.
func (s *TopicStore) EnsureAndLinkWork(ctx context.Context, rawNames []string, workKind, workID, authorAccountID string, authorUID int64, engagement int64, publishedAt int64) (api.EnsureResult, error) {
	cfg := config.Load(ctx, s.RuntimeCfg)
	parsed := hashtag.NormalizeBatch(rawNames, cfg.MaxTopicsPerWork)
	if len(parsed) == 0 {
		return api.EnsureResult{Topics: []api.TopicRef{}}, nil
	}
	now := s.nowMillis(0)
	if publishedAt <= 0 {
		publishedAt = now
	}
	refs := make([]api.TopicRef, 0, len(parsed))
	linked := 0
	for _, p := range parsed {
		t, created, err := s.EnsureTopic(ctx, api.EnsureTopicInput{
			Name:             p.Name,
			NormalizedName:   p.NormalizedName,
			CreatorAccountID: authorAccountID,
			CreatorUID:       authorUID,
			Now:              now,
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
		_, linkErr := s.AttachWork(ctx, api.AttachWorkInput{
			TopicID:         t.TopicID,
			WorkKind:        workKind,
			WorkID:          workID,
			AuthorAccountID: authorAccountID,
			AuthorUID:       authorUID,
			Engagement:      engagement,
			PublishedAt:     publishedAt,
			HotGravity:      cfg.HotGravity,
			AllowLocked:     false,
			Now:             now,
		})
		if errors.Is(linkErr, api.ErrTopicLocked) || errors.Is(linkErr, api.ErrTopicArchived) {
			continue
		}
		if linkErr != nil {
			return api.EnsureResult{}, linkErr
		}
		linked++
	}
	return api.EnsureResult{Topics: refs, LinkedCount: linked}, nil
}

// GetTopic resolves a topic by topicId or normalizedName.
func (s *TopicStore) GetTopic(ctx context.Context, topicRef string) (api.Topic, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Topic{}, err
	}
	doc, err := s.findTopicDoc(ctx, ds, topicRef)
	if err != nil {
		return api.Topic{}, err
	}
	return fromTopicDoc(doc), nil
}

// ListTopics lists active topics matching optional search query and category filter.
func (s *TopicStore) ListTopics(ctx context.Context, q api.ListTopicsQuery) ([]api.Topic, int64, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, 0, err
	}
	clauses := []datastore.Filter{datastore.Eq("status", api.TopicStatusActive)}
	if cat := strings.ToLower(strings.TrimSpace(q.Category)); cat != "" {
		clauses = append(clauses, datastore.Eq("category", cat))
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		cleaned := kw
		if disp, _, ok := hashtag.NormalizeName(kw); ok {
			cleaned = disp
		}
		clauses = append(clauses, datastore.Or(
			datastore.Contains("name", cleaned, true),
			datastore.Contains("normalizedName", cleaned, true),
			datastore.Contains("summary", cleaned, true),
		))
	}
	filter := datastore.And(clauses...)
	col := ds.Collection(topicsCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	page := max(1, q.Page)
	pageSize := q.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	var sortSpec []datastore.SortField
	switch q.Sort {
	case api.TopicSortWorks:
		sortSpec = []datastore.SortField{datastore.Desc("workCount"), datastore.Desc("hotScore"), datastore.Desc("createdAt")}
	case api.TopicSortLatest:
		sortSpec = []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("topicId")}
	default:
		sortSpec = []datastore.SortField{datastore.Desc("hotScore"), datastore.Desc("workCount"), datastore.Desc("createdAt")}
	}
	var docs []topicDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  sortSpec,
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Topic, len(docs))
	for i, d := range docs {
		out[i] = fromTopicDoc(d)
	}
	return out, total, nil
}

// UpdateTopic applies profile mutations and synchronizes cover asset references.
func (s *TopicStore) UpdateTopic(ctx context.Context, in api.UpdateTopicInput) (api.Topic, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Topic{}, err
	}
	now := s.nowMillis(in.Now)

	doc, findErr := s.findTopicDoc(ctx, ds, in.TopicID)
	if findErr != nil {
		return api.Topic{}, findErr
	}
	oldCover := doc.Cover
	mut := datastore.NewMutation().Set("updatedAt", now)
	if in.Summary != nil {
		doc.Summary = *in.Summary
		mut = mut.Set("summary", doc.Summary)
	}
	if in.Cover != nil {
		doc.Cover = *in.Cover
		mut = mut.Set("cover", doc.Cover)
	}
	if in.Category != nil {
		doc.Category = *in.Category
		mut = mut.Set("category", doc.Category)
	}
	if in.PinnedWorksSet {
		pinned := make([]pinnedWorkDoc, len(in.PinnedWorks))
		for i, p := range in.PinnedWorks {
			pinned[i] = pinnedWorkDoc{WorkKind: p.WorkKind, WorkID: p.WorkID}
		}
		doc.PinnedWorks = pinned
		mut = mut.Set("pinnedWorks", pinned)
	}
	if in.Locked != nil {
		doc.Locked = *in.Locked
		mut = mut.Set("locked", doc.Locked)
	}
	if in.Status != nil {
		doc.Status = *in.Status
		mut = mut.Set("status", doc.Status)
	}
	doc.UpdatedAt = now

	if err := s.syncTopicCover(ctx, in.ActorAccountID, doc.TopicID, oldCover, doc.Cover); err != nil {
		return api.Topic{}, err
	}
	if _, updErr := ds.Collection(topicsCollection).UpdateOne(ctx, datastore.Eq("topicId", doc.TopicID), mut, false); updErr != nil {
		return api.Topic{}, updErr
	}
	return fromTopicDoc(doc), nil
}

// ListTrendingTopics returns top active topics sorted by hotScore DESC.
func (s *TopicStore) ListTrendingTopics(ctx context.Context, category string, limit int) ([]api.Topic, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	clauses := []datastore.Filter{datastore.Eq("status", api.TopicStatusActive)}
	if cat := strings.ToLower(strings.TrimSpace(category)); cat != "" {
		clauses = append(clauses, datastore.Eq("category", cat))
	}
	var docs []topicDoc
	if err := ds.Collection(topicsCollection).Find(ctx, datastore.And(clauses...), datastore.FindOptions{
		Sort: []datastore.SortField{
			datastore.Desc("hotScore"),
			datastore.Desc("workCount"),
			datastore.Desc("createdAt"),
		},
		Limit: int64(limit),
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.Topic, len(docs))
	for i, d := range docs {
		out[i] = fromTopicDoc(d)
	}
	return out, nil
}

// AssignHost idempotently adds a user to a topic's host roster, enforcing MaxHosts.
func (s *TopicStore) AssignHost(ctx context.Context, in api.AssignHostInput) (api.Topic, bool, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Topic{}, false, err
	}
	now := s.nowMillis(in.Now)
	var updated api.Topic
	var changed bool

	err = s.withTx(ctx, func(txCtx context.Context) error {
		doc, findErr := s.findTopicDoc(txCtx, ds, in.TopicID)
		if findErr != nil {
			return findErr
		}
		for _, h := range doc.Hosts {
			if h.UID == in.UID || (in.AccountID != "" && h.AccountID == in.AccountID) {
				updated = fromTopicDoc(doc)
				changed = false
				return nil
			}
		}
		if in.MaxHosts > 0 && len(doc.Hosts) >= in.MaxHosts {
			return api.ErrHostLimitReached
		}
		doc.Hosts = append(doc.Hosts, topicHostDoc{
			AccountID:           in.AccountID,
			UID:                 in.UID,
			AssignedByAccountID: in.AssignedByAccountID,
			AssignedAt:          now,
		})
		doc.UpdatedAt = now
		if _, updErr := ds.Collection(topicsCollection).UpdateOne(
			txCtx,
			datastore.Eq("topicId", doc.TopicID),
			datastore.NewMutation().Set("hosts", doc.Hosts).Set("updatedAt", now),
			false,
		); updErr != nil {
			return updErr
		}
		updated = fromTopicDoc(doc)
		changed = true
		return nil
	})
	if err != nil {
		return api.Topic{}, false, err
	}
	return updated, changed, nil
}

// RevokeHost removes a host identified by uid from the topic's host roster.
func (s *TopicStore) RevokeHost(ctx context.Context, topicID string, uid int64, now int64) (api.Topic, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Topic{}, err
	}
	ts := s.nowMillis(now)
	var updated api.Topic

	err = s.withTx(ctx, func(txCtx context.Context) error {
		doc, findErr := s.findTopicDoc(txCtx, ds, topicID)
		if findErr != nil {
			return findErr
		}
		nextHosts := make([]topicHostDoc, 0, len(doc.Hosts))
		removed := false
		for _, h := range doc.Hosts {
			if h.UID == uid {
				removed = true
				continue
			}
			nextHosts = append(nextHosts, h)
		}
		if !removed {
			return api.ErrHostNotFound
		}
		doc.Hosts = nextHosts
		doc.UpdatedAt = ts
		if _, updErr := ds.Collection(topicsCollection).UpdateOne(
			txCtx,
			datastore.Eq("topicId", doc.TopicID),
			datastore.NewMutation().Set("hosts", doc.Hosts).Set("updatedAt", ts),
			false,
		); updErr != nil {
			return updErr
		}
		updated = fromTopicDoc(doc)
		return nil
	})
	if err != nil {
		return api.Topic{}, err
	}
	return updated, nil
}

// ListTimelineEvents lists curated milestones for a topic in chronological or reverse-chronological order.
func (s *TopicStore) ListTimelineEvents(ctx context.Context, q api.ListTimelineQuery) ([]api.TimelineEvent, int64, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, 0, err
	}
	clauses := []datastore.Filter{datastore.Eq("topicId", q.TopicID)}
	if tag := strings.TrimSpace(q.StageTag); tag != "" {
		clauses = append(clauses, datastore.Eq("stageTag", tag))
	}
	filter := datastore.And(clauses...)
	col := ds.Collection(timelineEventsCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	page := max(1, q.Page)
	pageSize := q.PageSize
	if pageSize < 1 {
		pageSize = 50
	}
	if pageSize > 100 {
		pageSize = 100
	}
	desc := q.Order != api.TimelineOrderAsc
	var docs []timelineEventDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort: []datastore.SortField{
			{Field: "occurredAt", Desc: desc},
			datastore.Asc("sortOrder"),
			{Field: "createdAt", Desc: desc},
		},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.TimelineEvent, len(docs))
	for i, d := range docs {
		out[i] = fromTimelineEventDoc(d)
	}
	return out, total, nil
}

// CreateTimelineEvent inserts a milestone into topic-timeline-events and increments topic.timelineCount atomically.
func (s *TopicStore) CreateTimelineEvent(ctx context.Context, in api.CreateTimelineEventInput) (api.TimelineEvent, error) {
	ds, err := s.ds()
	if err != nil {
		return api.TimelineEvent{}, err
	}
	now := s.nowMillis(in.Now)
	eventID, err := s.newUUID(now)
	if err != nil {
		return api.TimelineEvent{}, err
	}
	occurredAt := in.OccurredAt
	if occurredAt <= 0 {
		occurredAt = now
	}
	ev := api.TimelineEvent{
		EventID:         eventID,
		TopicID:         in.TopicID,
		Title:           in.Title,
		Summary:         in.Summary,
		OccurredAt:      occurredAt,
		SortOrder:       in.SortOrder,
		StageTag:        in.StageTag,
		LinkedWorkKind:  in.LinkedWorkKind,
		LinkedWorkID:    in.LinkedWorkID,
		SourceURL:       in.SourceURL,
		AuthorAccountID: in.AuthorAccountID,
		AuthorUID:       in.AuthorUID,
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	err = s.withTx(ctx, func(txCtx context.Context) error {
		doc, findErr := s.findTopicDoc(txCtx, ds, in.TopicID)
		if findErr != nil {
			return findErr
		}
		ev.TopicID = doc.TopicID
		if in.MaxEvents > 0 {
			cnt, cntErr := ds.Collection(timelineEventsCollection).Count(txCtx, datastore.Eq("topicId", doc.TopicID))
			if cntErr != nil {
				return cntErr
			}
			if cnt >= int64(in.MaxEvents) {
				return api.ErrTimelineLimitReached
			}
		}
		if insErr := ds.Collection(timelineEventsCollection).InsertOne(txCtx, toTimelineEventDoc(ev)); insErr != nil {
			return insErr
		}
		_, updErr := ds.Collection(topicsCollection).UpdateOne(
			txCtx,
			datastore.Eq("topicId", doc.TopicID),
			datastore.NewMutation().Inc("timelineCount", int64(1)).Set("updatedAt", now),
			false,
		)
		return updErr
	})
	if err != nil {
		return api.TimelineEvent{}, err
	}
	return ev, nil
}

// UpdateTimelineEvent partially mutates an existing timeline event belonging to TopicID.
func (s *TopicStore) UpdateTimelineEvent(ctx context.Context, in api.UpdateTimelineEventInput) (api.TimelineEvent, error) {
	ds, err := s.ds()
	if err != nil {
		return api.TimelineEvent{}, err
	}
	now := s.nowMillis(in.Now)
	filter := datastore.And(
		datastore.Eq("topicId", in.TopicID),
		datastore.Eq("eventId", in.EventID),
	)
	var doc timelineEventDoc
	col := ds.Collection(timelineEventsCollection)
	if err := col.FindOne(ctx, filter, datastore.FindOneOptions{}, &doc); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.TimelineEvent{}, api.ErrTimelineEventNotFound
		}
		return api.TimelineEvent{}, err
	}
	mut := datastore.NewMutation().Set("updatedAt", now)
	if in.Title != nil {
		doc.Title = *in.Title
		mut = mut.Set("title", doc.Title)
	}
	if in.Summary != nil {
		doc.Summary = *in.Summary
		mut = mut.Set("summary", doc.Summary)
	}
	if in.OccurredAt != nil {
		doc.OccurredAt = *in.OccurredAt
		mut = mut.Set("occurredAt", doc.OccurredAt)
	}
	if in.SortOrder != nil {
		doc.SortOrder = *in.SortOrder
		mut = mut.Set("sortOrder", doc.SortOrder)
	}
	if in.StageTag != nil {
		doc.StageTag = *in.StageTag
		mut = mut.Set("stageTag", doc.StageTag)
	}
	if in.LinkedWorkKind != nil {
		doc.LinkedWorkKind = *in.LinkedWorkKind
		mut = mut.Set("linkedWorkKind", doc.LinkedWorkKind)
	}
	if in.LinkedWorkID != nil {
		doc.LinkedWorkID = *in.LinkedWorkID
		mut = mut.Set("linkedWorkId", doc.LinkedWorkID)
	}
	if in.SourceURL != nil {
		doc.SourceURL = *in.SourceURL
		mut = mut.Set("sourceUrl", doc.SourceURL)
	}
	doc.UpdatedAt = now
	if _, err := col.UpdateOne(ctx, filter, mut, false); err != nil {
		return api.TimelineEvent{}, err
	}
	return fromTimelineEventDoc(doc), nil
}

// DeleteTimelineEvent removes a milestone and updates topic.timelineCount atomically.
func (s *TopicStore) DeleteTimelineEvent(ctx context.Context, topicID, eventID string, now int64) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	return s.withTx(ctx, func(txCtx context.Context) error {
		deleted, delErr := ds.Collection(timelineEventsCollection).DeleteOne(txCtx, datastore.And(
			datastore.Eq("topicId", topicID),
			datastore.Eq("eventId", eventID),
		))
		if delErr != nil {
			return delErr
		}
		if deleted == 0 {
			return api.ErrTimelineEventNotFound
		}
		remaining, cntErr := ds.Collection(timelineEventsCollection).Count(txCtx, datastore.Eq("topicId", topicID))
		if cntErr != nil {
			return cntErr
		}
		_, updErr := ds.Collection(topicsCollection).UpdateOne(
			txCtx,
			datastore.Eq("topicId", topicID),
			datastore.NewMutation().Set("timelineCount", remaining).Set("updatedAt", ts),
			false,
		)
		return updErr
	})
}

// AttachWork links a published work to a topic, computes work-link hotScore, and
// recalculates the topic's aggregated hotScore using time-decay gravity.
func (s *TopicStore) AttachWork(ctx context.Context, in api.AttachWorkInput) (api.AttachWorkOutcome, error) {
	ds, err := s.ds()
	if err != nil {
		return api.AttachWorkOutcome{}, err
	}
	now := s.nowMillis(in.Now)
	publishedAt := in.PublishedAt
	if publishedAt <= 0 {
		publishedAt = now
	}
	gravity := hotscore.ClampGravity(in.HotGravity)
	linkScore := hotscore.WorkScore(in.Engagement, publishedAt, now, gravity)

	var out api.AttachWorkOutcome
	err = s.withTx(ctx, func(txCtx context.Context) error {
		topic, findErr := s.findTopicDoc(txCtx, ds, in.TopicID)
		if findErr != nil {
			return findErr
		}
		if topic.Status != api.TopicStatusActive {
			return api.ErrTopicArchived
		}
		if topic.Locked && !in.AllowLocked {
			return api.ErrTopicLocked
		}

		linksCol := ds.Collection(workLinksCollection)
		linkFilter := datastore.And(
			datastore.Eq("topicId", topic.TopicID),
			datastore.Eq("workKind", in.WorkKind),
			datastore.Eq("workId", in.WorkID),
		)
		var existing workLinkDoc
		exErr := linksCol.FindOne(txCtx, linkFilter, datastore.FindOneOptions{}, &existing)
		created := false
		var savedLink api.TopicWorkLink

		switch {
		case errors.Is(exErr, datastore.ErrNotFound):
			savedLink = api.TopicWorkLink{
				TopicID:         topic.TopicID,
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
			if insErr := linksCol.InsertOne(txCtx, toWorkLinkDoc(savedLink)); insErr != nil {
				return insErr
			}
			created = true
		case exErr != nil:
			return exErr
		default:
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
			if _, updErr := linksCol.UpdateOne(txCtx, linkFilter, datastore.NewMutation().
				Set("authorAccountId", existing.AuthorAccountID).
				Set("authorUid", existing.AuthorUID).
				Set("engagement", existing.Engagement).
				Set("hotScore", existing.HotScore).
				Set("publishedAt", existing.PublishedAt).
				Set("updatedAt", now),
				false,
			); updErr != nil {
				return updErr
			}
			savedLink = fromWorkLinkDoc(existing)
		}

		workCount := topic.WorkCount
		if created {
			workCount++
		}
		signals, sigErr := s.sampleLinkSignals(txCtx, linksCol, topic.TopicID)
		if sigErr != nil {
			return sigErr
		}
		lastAct := max(topic.LastActivityAt, now)
		newTopicScore := hotscore.TopicScore(workCount, signals, lastAct, now, gravity)

		if _, updErr := ds.Collection(topicsCollection).UpdateOne(
			txCtx,
			datastore.Eq("topicId", topic.TopicID),
			datastore.NewMutation().
				Set("workCount", workCount).
				Set("hotScore", newTopicScore).
				Set("lastActivityAt", lastAct).
				Set("updatedAt", now),
			false,
		); updErr != nil {
			return updErr
		}

		out = api.AttachWorkOutcome{
			Link:          savedLink,
			TopicHotScore: newTopicScore,
			TopicWorks:    workCount,
			Created:       created,
		}
		return nil
	})
	if err != nil {
		return api.AttachWorkOutcome{}, err
	}
	return out, nil
}

func (s *TopicStore) sampleLinkSignals(ctx context.Context, col datastore.Collection, topicID string) ([]hotscore.LinkSignal, error) {
	var rows []struct {
		Engagement  int64 `store:"engagement"`
		PublishedAt int64 `store:"publishedAt"`
	}
	if err := col.Find(ctx, datastore.Eq("topicId", topicID), datastore.FindOptions{
		Sort:       []datastore.SortField{datastore.Desc("createdAt")},
		Limit:      hotScoreSampleLimit,
		Projection: []string{"engagement", "publishedAt"},
	}, &rows); err != nil {
		return nil, err
	}
	signals := make([]hotscore.LinkSignal, len(rows))
	for i, row := range rows {
		signals[i] = hotscore.LinkSignal{
			Engagement:  row.Engagement,
			PublishedAt: row.PublishedAt,
		}
	}
	return signals, nil
}

// ListTopicWorks returns works attached to a topic ordered by hotScore DESC or createdAt DESC.
func (s *TopicStore) ListTopicWorks(ctx context.Context, q api.ListTopicWorksQuery) ([]api.TopicWorkLink, int64, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, 0, err
	}
	clauses := []datastore.Filter{datastore.Eq("topicId", q.TopicID)}
	if kind := strings.ToLower(strings.TrimSpace(q.WorkKind)); kind != "" {
		clauses = append(clauses, datastore.Eq("workKind", kind))
	}
	filter := datastore.And(clauses...)
	col := ds.Collection(workLinksCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	page := max(1, q.Page)
	pageSize := q.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	sortSpec := []datastore.SortField{datastore.Desc("hotScore"), datastore.Desc("createdAt")}
	if q.Sort == api.WorkSortLatest {
		sortSpec = []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("workId")}
	}
	var docs []workLinkDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  sortSpec,
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.TopicWorkLink, len(docs))
	for i, d := range docs {
		out[i] = fromWorkLinkDoc(d)
	}
	return out, total, nil
}

// SearchLocalTopics performs fallback search across active topics for search.sources@1.
func (s *TopicStore) SearchLocalTopics(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	limit := q.Limit
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	clauses := []datastore.Filter{datastore.Eq("status", api.TopicStatusActive)}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		cleaned := kw
		if disp, _, ok := hashtag.NormalizeName(kw); ok {
			cleaned = disp
		}
		clauses = append(clauses, datastore.Or(
			datastore.Contains("name", cleaned, true),
			datastore.Contains("normalizedName", cleaned, true),
			datastore.Contains("summary", cleaned, true),
		))
	}
	if q.AuthorUID != nil {
		clauses = append(clauses, datastore.Eq("creatorUid", *q.AuthorUID))
	}
	if cat := strings.ToLower(strings.TrimSpace(q.Partition)); cat != "" {
		clauses = append(clauses, datastore.Eq("category", cat))
	}
	if q.PublishedFrom != nil {
		clauses = append(clauses, datastore.Gte("createdAt", *q.PublishedFrom))
	}
	if q.PublishedTo != nil {
		clauses = append(clauses, datastore.Lte("createdAt", *q.PublishedTo))
	}
	sortSpec := []datastore.SortField{datastore.Desc("hotScore"), datastore.Desc("workCount"), datastore.Desc("createdAt")}
	if q.SortBy == "latest" {
		sortSpec = []datastore.SortField{datastore.Desc("createdAt")}
	}
	var docs []topicDoc
	if err := ds.Collection(topicsCollection).Find(ctx, datastore.And(clauses...), datastore.FindOptions{
		Sort:  sortSpec,
		Limit: int64(limit),
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]content.SearchItem, 0, len(docs))
	for _, d := range docs {
		out = append(out, content.SearchItem{
			Kind:            "topic",
			ID:              d.TopicID,
			Title:           d.Name,
			Snippet:         d.Summary,
			CoverURL:        d.Cover,
			AuthorAccountID: d.CreatorAccountID,
			AuthorUID:       d.CreatorUID,
			Partition:       d.Category,
			Views:           d.ViewCount,
			PublishedAt:     d.CreatedAt,
			Score:           d.HotScore,
		})
	}
	return out, nil
}
