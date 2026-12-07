package store

import (
	"context"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/internal/hashtag"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/internal/hotscore"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const hotScoreSampleLimit = 100

// AssetReferences structurally matches assets.references@1 without cross-leaf Go imports.
type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}

// TopicStore implements api.Store and api.Ensurer over the three MongoDB collections
// owned by domains.topics.
type TopicStore struct {
	DB         docconn.Connection
	Tx         transaction.Transactor
	Clock      clock.Source
	Random     io.Reader
	RuntimeCfg runtimecfg.Reader
	References AssetReferences
}

func (s *TopicStore) database() (*mongo.Database, error) {
	if s == nil || s.DB == nil {
		return nil, errors.New("topics database unavailable")
	}
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("topics database unavailable")
	}
	return db, nil
}

func (s *TopicStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Tx != nil {
		return s.Tx.Within(ctx, fn)
	}
	return fn(ctx)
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
	entity := "topic/" + topicID
	if newCover != "" {
		if err := s.References.Attach(ctx, owner, api.PurposeTopicCover, entity, "cover", newCover); err != nil {
			return mapAssetRefError(err)
		}
		return nil
	}
	if oldCover != "" {
		if err := s.References.Detach(ctx, owner, api.PurposeTopicCover, entity, "cover"); err != nil {
			return mapAssetRefError(err)
		}
	}
	return nil
}

func (s *TopicStore) findTopicDoc(ctx context.Context, db *mongo.Database, topicRef string) (topicDoc, error) {
	raw := strings.TrimSpace(topicRef)
	if raw == "" {
		return topicDoc{}, api.ErrTopicNotFound
	}
	orConds := []bson.M{{"topicId": raw}}
	if _, normKey, ok := hashtag.NormalizeName(raw); ok {
		orConds = append(orConds, bson.M{"normalizedName": normKey})
	} else {
		orConds = append(orConds, bson.M{"normalizedName": strings.ToLower(raw)})
	}
	var doc topicDoc
	err := db.Collection(topicsCollection).FindOne(ctx, bson.M{"$or": orConds}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return topicDoc{}, api.ErrTopicNotFound
	}
	if err != nil {
		return topicDoc{}, err
	}
	return doc, nil
}

// EnsureTopic idempotently creates or returns an existing topic by NormalizedName.
func (s *TopicStore) EnsureTopic(ctx context.Context, in api.EnsureTopicInput) (api.Topic, bool, error) {
	db, err := s.database()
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
	findErr := db.Collection(topicsCollection).FindOne(ctx, bson.M{"normalizedName": normKey}).Decode(&existing)
	if findErr == nil {
		return fromTopicDoc(existing), false, nil
	}
	if !errors.Is(findErr, mongo.ErrNoDocuments) {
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

	err = s.withTx(ctx, func(txCtx context.Context) error {
		if _, insErr := db.Collection(topicsCollection).InsertOne(txCtx, toTopicDoc(topic)); insErr != nil {
			return insErr
		}
		return s.syncTopicCover(txCtx, in.CreatorAccountID, topicID, "", topic.Cover)
	})
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			var raced topicDoc
			if rErr := db.Collection(topicsCollection).FindOne(ctx, bson.M{"normalizedName": normKey}).Decode(&raced); rErr == nil {
				return fromTopicDoc(raced), false, nil
			}
		}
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
	db, err := s.database()
	if err != nil {
		return api.Topic{}, err
	}
	doc, err := s.findTopicDoc(ctx, db, topicRef)
	if err != nil {
		return api.Topic{}, err
	}
	return fromTopicDoc(doc), nil
}

// ListTopics lists active topics matching optional search query and category filter.
func (s *TopicStore) ListTopics(ctx context.Context, q api.ListTopicsQuery) ([]api.Topic, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{"status": api.TopicStatusActive}
	if cat := strings.ToLower(strings.TrimSpace(q.Category)); cat != "" {
		filter["category"] = cat
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		cleaned := kw
		if disp, _, ok := hashtag.NormalizeName(kw); ok {
			cleaned = disp
		}
		rx := bson.M{"$regex": regexp.QuoteMeta(cleaned), "$options": "i"}
		filter["$or"] = []bson.M{
			{"name": rx},
			{"normalizedName": rx},
			{"summary": rx},
		}
	}
	col := db.Collection(topicsCollection)
	total, err := col.CountDocuments(ctx, filter)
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
	var sortSpec bson.D
	switch q.Sort {
	case api.TopicSortWorks:
		sortSpec = bson.D{{Key: "workCount", Value: -1}, {Key: "hotScore", Value: -1}, {Key: "createdAt", Value: -1}}
	case api.TopicSortLatest:
		sortSpec = bson.D{{Key: "createdAt", Value: -1}, {Key: "topicId", Value: -1}}
	default:
		sortSpec = bson.D{{Key: "hotScore", Value: -1}, {Key: "workCount", Value: -1}, {Key: "createdAt", Value: -1}}
	}
	cursor, err := col.Find(ctx, filter, options.Find().
		SetSort(sortSpec).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)),
	)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors after topic directory iteration do not invalidate decoded results.
		_ = cursor.Close(ctx)
	}()

	var docs []topicDoc
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Topic, len(docs))
	for i, d := range docs {
		out[i] = fromTopicDoc(d)
	}
	return out, total, nil
}

// UpdateTopic applies profile mutations and synchronizes cover asset references atomically.
func (s *TopicStore) UpdateTopic(ctx context.Context, in api.UpdateTopicInput) (api.Topic, error) {
	db, err := s.database()
	if err != nil {
		return api.Topic{}, err
	}
	now := s.nowMillis(in.Now)
	var saved api.Topic

	err = s.withTx(ctx, func(txCtx context.Context) error {
		doc, findErr := s.findTopicDoc(txCtx, db, in.TopicID)
		if findErr != nil {
			return findErr
		}
		oldCover := doc.Cover
		setFields := bson.M{"updatedAt": now}
		if in.Summary != nil {
			doc.Summary = *in.Summary
			setFields["summary"] = doc.Summary
		}
		if in.Cover != nil {
			doc.Cover = *in.Cover
			setFields["cover"] = doc.Cover
		}
		if in.Category != nil {
			doc.Category = *in.Category
			setFields["category"] = doc.Category
		}
		if in.PinnedWorksSet {
			pinned := make([]pinnedWorkDoc, len(in.PinnedWorks))
			for i, p := range in.PinnedWorks {
				pinned[i] = pinnedWorkDoc{WorkKind: p.WorkKind, WorkID: p.WorkID}
			}
			doc.PinnedWorks = pinned
			setFields["pinnedWorks"] = pinned
		}
		if in.Locked != nil {
			doc.Locked = *in.Locked
			setFields["locked"] = doc.Locked
		}
		if in.Status != nil {
			doc.Status = *in.Status
			setFields["status"] = doc.Status
		}
		doc.UpdatedAt = now
		if _, updErr := db.Collection(topicsCollection).UpdateOne(
			txCtx,
			bson.M{"topicId": doc.TopicID},
			bson.M{"$set": setFields},
		); updErr != nil {
			return updErr
		}
		if err := s.syncTopicCover(txCtx, in.ActorAccountID, doc.TopicID, oldCover, doc.Cover); err != nil {
			return err
		}
		saved = fromTopicDoc(doc)
		return nil
	})
	if err != nil {
		return api.Topic{}, err
	}
	return saved, nil
}

// ListTrendingTopics returns top active topics sorted by hotScore DESC.
func (s *TopicStore) ListTrendingTopics(ctx context.Context, category string, limit int) ([]api.Topic, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	filter := bson.M{"status": api.TopicStatusActive}
	if cat := strings.ToLower(strings.TrimSpace(category)); cat != "" {
		filter["category"] = cat
	}
	cursor, err := db.Collection(topicsCollection).Find(ctx, filter, options.Find().
		SetSort(bson.D{
			{Key: "hotScore", Value: -1},
			{Key: "workCount", Value: -1},
			{Key: "createdAt", Value: -1},
		}).
		SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors after trending topic iteration do not invalidate decoded results.
		_ = cursor.Close(ctx)
	}()
	var docs []topicDoc
	if err := cursor.All(ctx, &docs); err != nil {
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
	db, err := s.database()
	if err != nil {
		return api.Topic{}, false, err
	}
	now := s.nowMillis(in.Now)
	var updated api.Topic
	var changed bool

	err = s.withTx(ctx, func(txCtx context.Context) error {
		doc, findErr := s.findTopicDoc(txCtx, db, in.TopicID)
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
		if _, updErr := db.Collection(topicsCollection).UpdateOne(
			txCtx,
			bson.M{"topicId": doc.TopicID},
			bson.M{"$set": bson.M{"hosts": doc.Hosts, "updatedAt": now}},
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
	db, err := s.database()
	if err != nil {
		return api.Topic{}, err
	}
	ts := s.nowMillis(now)
	var updated api.Topic

	err = s.withTx(ctx, func(txCtx context.Context) error {
		doc, findErr := s.findTopicDoc(txCtx, db, topicID)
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
		if _, updErr := db.Collection(topicsCollection).UpdateOne(
			txCtx,
			bson.M{"topicId": doc.TopicID},
			bson.M{"$set": bson.M{"hosts": doc.Hosts, "updatedAt": ts}},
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
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{"topicId": q.TopicID}
	if tag := strings.TrimSpace(q.StageTag); tag != "" {
		filter["stageTag"] = tag
	}
	col := db.Collection(timelineEventsCollection)
	total, err := col.CountDocuments(ctx, filter)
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
	occurredDir := -1
	if q.Order == api.TimelineOrderAsc {
		occurredDir = 1
	}
	cursor, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{
			{Key: "occurredAt", Value: occurredDir},
			{Key: "sortOrder", Value: 1},
			{Key: "createdAt", Value: occurredDir},
		}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)),
	)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors after timeline iteration do not invalidate decoded milestones.
		_ = cursor.Close(ctx)
	}()
	var docs []timelineEventDoc
	if err := cursor.All(ctx, &docs); err != nil {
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
	db, err := s.database()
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
		doc, findErr := s.findTopicDoc(txCtx, db, in.TopicID)
		if findErr != nil {
			return findErr
		}
		ev.TopicID = doc.TopicID
		if in.MaxEvents > 0 {
			cnt, cntErr := db.Collection(timelineEventsCollection).CountDocuments(txCtx, bson.M{"topicId": doc.TopicID})
			if cntErr != nil {
				return cntErr
			}
			if cnt >= int64(in.MaxEvents) {
				return api.ErrTimelineLimitReached
			}
		}
		if _, insErr := db.Collection(timelineEventsCollection).InsertOne(txCtx, toTimelineEventDoc(ev)); insErr != nil {
			return insErr
		}
		_, updErr := db.Collection(topicsCollection).UpdateOne(
			txCtx,
			bson.M{"topicId": doc.TopicID},
			bson.M{
				"$inc": bson.M{"timelineCount": 1},
				"$set": bson.M{"updatedAt": now},
			},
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
	db, err := s.database()
	if err != nil {
		return api.TimelineEvent{}, err
	}
	now := s.nowMillis(in.Now)
	var doc timelineEventDoc
	col := db.Collection(timelineEventsCollection)
	if err := col.FindOne(ctx, bson.M{"topicId": in.TopicID, "eventId": in.EventID}).Decode(&doc); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.TimelineEvent{}, api.ErrTimelineEventNotFound
		}
		return api.TimelineEvent{}, err
	}
	setFields := bson.M{"updatedAt": now}
	if in.Title != nil {
		doc.Title = *in.Title
		setFields["title"] = doc.Title
	}
	if in.Summary != nil {
		doc.Summary = *in.Summary
		setFields["summary"] = doc.Summary
	}
	if in.OccurredAt != nil {
		doc.OccurredAt = *in.OccurredAt
		setFields["occurredAt"] = doc.OccurredAt
	}
	if in.SortOrder != nil {
		doc.SortOrder = *in.SortOrder
		setFields["sortOrder"] = doc.SortOrder
	}
	if in.StageTag != nil {
		doc.StageTag = *in.StageTag
		setFields["stageTag"] = doc.StageTag
	}
	if in.LinkedWorkKind != nil {
		doc.LinkedWorkKind = *in.LinkedWorkKind
		setFields["linkedWorkKind"] = doc.LinkedWorkKind
	}
	if in.LinkedWorkID != nil {
		doc.LinkedWorkID = *in.LinkedWorkID
		setFields["linkedWorkId"] = doc.LinkedWorkID
	}
	if in.SourceURL != nil {
		doc.SourceURL = *in.SourceURL
		setFields["sourceUrl"] = doc.SourceURL
	}
	doc.UpdatedAt = now
	if _, err := col.UpdateOne(ctx, bson.M{"topicId": in.TopicID, "eventId": in.EventID}, bson.M{"$set": setFields}); err != nil {
		return api.TimelineEvent{}, err
	}
	return fromTimelineEventDoc(doc), nil
}

// DeleteTimelineEvent removes a milestone and updates topic.timelineCount atomically.
func (s *TopicStore) DeleteTimelineEvent(ctx context.Context, topicID, eventID string, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	ts := s.nowMillis(now)
	return s.withTx(ctx, func(txCtx context.Context) error {
		res, delErr := db.Collection(timelineEventsCollection).DeleteOne(txCtx, bson.M{
			"topicId": topicID,
			"eventId": eventID,
		})
		if delErr != nil {
			return delErr
		}
		if res.DeletedCount == 0 {
			return api.ErrTimelineEventNotFound
		}
		remaining, cntErr := db.Collection(timelineEventsCollection).CountDocuments(txCtx, bson.M{"topicId": topicID})
		if cntErr != nil {
			return cntErr
		}
		_, updErr := db.Collection(topicsCollection).UpdateOne(
			txCtx,
			bson.M{"topicId": topicID},
			bson.M{"$set": bson.M{"timelineCount": remaining, "updatedAt": ts}},
		)
		return updErr
	})
}

// AttachWork links a published work to a topic, computes work-link hotScore, and
// recalculates the topic's aggregated hotScore using time-decay gravity.
func (s *TopicStore) AttachWork(ctx context.Context, in api.AttachWorkInput) (api.AttachWorkOutcome, error) {
	db, err := s.database()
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
		topic, findErr := s.findTopicDoc(txCtx, db, in.TopicID)
		if findErr != nil {
			return findErr
		}
		if topic.Status != api.TopicStatusActive {
			return api.ErrTopicArchived
		}
		if topic.Locked && !in.AllowLocked {
			return api.ErrTopicLocked
		}

		linksCol := db.Collection(workLinksCollection)
		linkFilter := bson.M{
			"topicId":  topic.TopicID,
			"workKind": in.WorkKind,
			"workId":   in.WorkID,
		}
		var existing workLinkDoc
		exErr := linksCol.FindOne(txCtx, linkFilter).Decode(&existing)
		created := false
		var savedLink api.TopicWorkLink

		switch {
		case errors.Is(exErr, mongo.ErrNoDocuments):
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
			if _, insErr := linksCol.InsertOne(txCtx, toWorkLinkDoc(savedLink)); insErr != nil {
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
			if _, updErr := linksCol.UpdateOne(txCtx, linkFilter, bson.M{"$set": bson.M{
				"authorAccountId": existing.AuthorAccountID,
				"authorUid":       existing.AuthorUID,
				"engagement":      existing.Engagement,
				"hotScore":        existing.HotScore,
				"publishedAt":     existing.PublishedAt,
				"updatedAt":       now,
			}}); updErr != nil {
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

		if _, updErr := db.Collection(topicsCollection).UpdateOne(
			txCtx,
			bson.M{"topicId": topic.TopicID},
			bson.M{"$set": bson.M{
				"workCount":      workCount,
				"hotScore":       newTopicScore,
				"lastActivityAt": lastAct,
				"updatedAt":      now,
			}},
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

func (s *TopicStore) sampleLinkSignals(ctx context.Context, col *mongo.Collection, topicID string) ([]hotscore.LinkSignal, error) {
	cursor, err := col.Find(ctx, bson.M{"topicId": topicID}, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}}).
		SetLimit(hotScoreSampleLimit).
		SetProjection(bson.M{"engagement": 1, "publishedAt": 1}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors on bounded score sampling do not invalidate collected signals.
		_ = cursor.Close(ctx)
	}()
	signals := make([]hotscore.LinkSignal, 0, 16)
	for cursor.Next(ctx) {
		var row struct {
			Engagement  int64 `bson:"engagement"`
			PublishedAt int64 `bson:"publishedAt"`
		}
		if err := cursor.Decode(&row); err != nil {
			return nil, err
		}
		signals = append(signals, hotscore.LinkSignal{
			Engagement:  row.Engagement,
			PublishedAt: row.PublishedAt,
		})
	}
	return signals, cursor.Err()
}

// ListTopicWorks returns works attached to a topic ordered by hotScore DESC or createdAt DESC.
func (s *TopicStore) ListTopicWorks(ctx context.Context, q api.ListTopicWorksQuery) ([]api.TopicWorkLink, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	filter := bson.M{"topicId": q.TopicID}
	if kind := strings.ToLower(strings.TrimSpace(q.WorkKind)); kind != "" {
		filter["workKind"] = kind
	}
	col := db.Collection(workLinksCollection)
	total, err := col.CountDocuments(ctx, filter)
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
	sortSpec := bson.D{{Key: "hotScore", Value: -1}, {Key: "createdAt", Value: -1}}
	if q.Sort == api.WorkSortLatest {
		sortSpec = bson.D{{Key: "createdAt", Value: -1}, {Key: "workId", Value: -1}}
	}
	cursor, err := col.Find(ctx, filter, options.Find().
		SetSort(sortSpec).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)),
	)
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Cursor close errors after topic work-link iteration do not invalidate decoded rows.
		_ = cursor.Close(ctx)
	}()
	var docs []workLinkDoc
	if err := cursor.All(ctx, &docs); err != nil {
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
	db, err := s.database()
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
	filter := bson.M{"status": api.TopicStatusActive}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		cleaned := kw
		if disp, _, ok := hashtag.NormalizeName(kw); ok {
			cleaned = disp
		}
		rx := bson.M{"$regex": regexp.QuoteMeta(cleaned), "$options": "i"}
		filter["$or"] = []bson.M{
			{"name": rx},
			{"normalizedName": rx},
			{"summary": rx},
		}
	}
	if q.AuthorUID != nil {
		filter["creatorUid"] = *q.AuthorUID
	}
	if cat := strings.ToLower(strings.TrimSpace(q.Partition)); cat != "" {
		filter["category"] = cat
	}
	if q.PublishedFrom != nil || q.PublishedTo != nil {
		rng := bson.M{}
		if q.PublishedFrom != nil {
			rng["$gte"] = *q.PublishedFrom
		}
		if q.PublishedTo != nil {
			rng["$lte"] = *q.PublishedTo
		}
		filter["createdAt"] = rng
	}
	sortSpec := bson.D{{Key: "hotScore", Value: -1}, {Key: "workCount", Value: -1}, {Key: "createdAt", Value: -1}}
	if q.SortBy == "latest" {
		sortSpec = bson.D{{Key: "createdAt", Value: -1}}
	}
	cursor, err := db.Collection(topicsCollection).Find(ctx, filter,
		options.Find().SetSort(sortSpec).SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor close errors on read completion do not invalidate decoded search results.
		_ = cursor.Close(ctx)
	}()

	var docs []topicDoc
	if err := cursor.All(ctx, &docs); err != nil {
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
