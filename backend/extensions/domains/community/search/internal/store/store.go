package store

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/hotboard"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/textnorm"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	hotEventRetentionDays = 30
	defaultDocScanLimit   = 1000
	maxDocScanLimit       = 5000
)

// SearchStore implements api.Store over the five private MongoDB collections owned by domains.search.
type SearchStore struct {
	DB     docconn.Connection
	Tx     transaction.Transactor
	Clock  clock.Source
	Random io.Reader
}

func (s *SearchStore) database() (*mongo.Database, error) {
	if s == nil || s.DB == nil {
		return nil, api.ErrUnavailable
	}
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, api.ErrUnavailable
	}
	return db, nil
}

func (s *SearchStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Tx != nil {
		return s.Tx.Within(ctx, fn)
	}
	return fn(ctx)
}

func (s *SearchStore) nowMillis(explicit int64) int64 {
	if explicit > 0 {
		return explicit
	}
	return clock.Now(s.Clock).UTC().UnixMilli()
}

func (s *SearchStore) newUUID(nowMillis int64) (string, error) {
	return entropy.UUIDv7At(entropy.Reader(s.Random), time.UnixMilli(nowMillis))
}

// UpsertDocument stores or updates one enriched cross-genre search projection.
func (s *SearchStore) UpsertDocument(ctx context.Context, doc api.SearchDocument) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	if doc.DocKey == "" {
		doc.DocKey = api.MakeDocKey(doc.Kind, doc.ID)
	}
	if doc.DocKey == "" {
		return api.ErrInvalidInput
	}
	if doc.UpdatedAt <= 0 {
		doc.UpdatedAt = s.nowMillis(0)
	}
	if doc.PublishedAt <= 0 {
		doc.PublishedAt = doc.UpdatedAt
	}
	raw := fromAPIDocument(doc)
	_, err = db.Collection(documentsCollection).ReplaceOne(
		ctx,
		bson.M{"docKey": raw.DocKey},
		raw,
		options.Replace().SetUpsert(true),
	)
	return err
}

// DeleteDocument deletes one indexed document by kind and id.
func (s *SearchStore) DeleteDocument(ctx context.Context, kind, id string) (bool, error) {
	db, err := s.database()
	if err != nil {
		return false, err
	}
	docKey := api.MakeDocKey(kind, id)
	if docKey == "" {
		return false, api.ErrInvalidInput
	}
	res, err := db.Collection(documentsCollection).DeleteOne(ctx, bson.M{"docKey": docKey})
	if err != nil {
		return false, err
	}
	return res.DeletedCount > 0, nil
}

// GetDocument fetches one indexed document by kind and id.
func (s *SearchStore) GetDocument(ctx context.Context, kind, id string) (api.SearchDocument, bool, error) {
	db, err := s.database()
	if err != nil {
		return api.SearchDocument{}, false, err
	}
	docKey := api.MakeDocKey(kind, id)
	if docKey == "" {
		return api.SearchDocument{}, false, nil
	}
	var raw searchDocumentDoc
	err = db.Collection(documentsCollection).FindOne(ctx, bson.M{"docKey": docKey}).Decode(&raw)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.SearchDocument{}, false, nil
	}
	if err != nil {
		return api.SearchDocument{}, false, err
	}
	return toAPIDocument(raw), true, nil
}

// ListDocuments fetches bounded candidate documents matching structured metadata filters.
func (s *SearchStore) ListDocuments(ctx context.Context, f api.DocumentFilter) ([]api.SearchDocument, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	query := bson.M{}
	if len(f.Kinds) > 0 {
		query["kind"] = bson.M{"$in": f.Kinds}
	}
	if f.AuthorUID != nil {
		query["authorUid"] = *f.AuthorUID
	}
	if p := strings.ToLower(strings.TrimSpace(f.Partition)); p != "" {
		query["partition"] = p
	}
	if sp := strings.ToLower(strings.TrimSpace(f.SubPartition)); sp != "" {
		query["subPartition"] = sp
	}
	if f.HasSubtitles != nil {
		query["hasSubtitles"] = *f.HasSubtitles
	}
	if f.MinDuration != nil || f.MaxDuration != nil {
		rng := bson.M{}
		if f.MinDuration != nil {
			rng["$gte"] = *f.MinDuration
		}
		if f.MaxDuration != nil {
			rng["$lte"] = *f.MaxDuration
		}
		query["durationSeconds"] = rng
	}
	if f.PublishedFrom != nil || f.PublishedTo != nil {
		rng := bson.M{}
		if f.PublishedFrom != nil {
			rng["$gte"] = *f.PublishedFrom
		}
		if f.PublishedTo != nil {
			rng["$lte"] = *f.PublishedTo
		}
		query["publishedAt"] = rng
	}
	if f.RequireVector {
		query["hasEmbedding"] = true
	}
	if f.RequireImage {
		query["hasImage"] = true
	}

	limit := f.Limit
	if limit <= 0 {
		limit = defaultDocScanLimit
	}
	if limit > maxDocScanLimit {
		limit = maxDocScanLimit
	}

	cur, err := db.Collection(documentsCollection).Find(
		ctx,
		query,
		options.Find().
			SetSort(bson.D{{Key: "publishedAt", Value: -1}, {Key: "docKey", Value: 1}}).
			SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Read-only search documents cursor already decoded; closing error does not affect returned slice.
		_ = cur.Close(ctx)
	}()

	var rawDocs []searchDocumentDoc
	if err := cur.All(ctx, &rawDocs); err != nil {
		return nil, err
	}
	out := make([]api.SearchDocument, 0, len(rawDocs))
	for _, d := range rawDocs {
		out = append(out, toAPIDocument(d))
	}
	return out, nil
}

// ListSynonyms returns persisted synonym groups ordered by groupId.
func (s *SearchStore) ListSynonyms(ctx context.Context, onlyEnabled bool) ([]api.SynonymGroup, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	filter := bson.M{}
	if onlyEnabled {
		filter["enabled"] = true
	}
	cur, err := db.Collection(synonymsCollection).Find(
		ctx,
		filter,
		options.Find().SetSort(bson.D{{Key: "groupId", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Read-only synonyms cursor already decoded; closing error does not affect returned slice.
		_ = cur.Close(ctx)
	}()
	var docs []synonymGroupDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.SynonymGroup, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPISynonym(d))
	}
	return out, nil
}

// ReplaceSynonyms atomically replaces the curated synonym groups in search-synonyms.
func (s *SearchStore) ReplaceSynonyms(ctx context.Context, groups []api.SynonymGroup, nowMillis int64) ([]api.SynonymGroup, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	now := s.nowMillis(nowMillis)
	prepared := make([]api.SynonymGroup, 0, len(groups))
	docs := make([]any, 0, len(groups))
	for _, g := range groups {
		gid := strings.TrimSpace(g.GroupID)
		if gid == "" {
			id, idErr := s.newUUID(now)
			if idErr != nil {
				return nil, idErr
			}
			gid = id
		}
		normTerms := make([]string, 0, len(g.Terms))
		seen := map[string]bool{}
		cleanTerms := make([]string, 0, len(g.Terms))
		for _, t := range g.Terms {
			trimmed := strings.TrimSpace(t)
			nt := textnorm.Normalize(trimmed)
			if trimmed == "" || nt == "" || seen[nt] {
				continue
			}
			seen[nt] = true
			cleanTerms = append(cleanTerms, trimmed)
			normTerms = append(normTerms, nt)
		}
		if len(cleanTerms) < 2 {
			continue
		}
		item := api.SynonymGroup{
			GroupID:         gid,
			Terms:           cleanTerms,
			NormalizedTerms: normTerms,
			Enabled:         g.Enabled,
			UpdatedAt:       now,
		}
		prepared = append(prepared, item)
		docs = append(docs, fromAPISynonym(item))
	}

	col := db.Collection(synonymsCollection)
	err = s.withTx(ctx, func(txCtx context.Context) error {
		if _, delErr := col.DeleteMany(txCtx, bson.M{}); delErr != nil {
			return delErr
		}
		if len(docs) > 0 {
			if _, insErr := col.InsertMany(txCtx, docs); insErr != nil {
				return insErr
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return prepared, nil
}

// UpsertHistory upserts a deduplicated recent search entry for (accountId, normalizedQuery)
// and trims oldest entries beyond maxPerUser.
func (s *SearchStore) UpsertHistory(
	ctx context.Context,
	accountID, query, normalizedQuery string,
	maxPerUser int,
	nowMillis int64,
) (api.HistoryEntry, error) {
	db, err := s.database()
	if err != nil {
		return api.HistoryEntry{}, err
	}
	accountID = strings.TrimSpace(accountID)
	query = strings.TrimSpace(query)
	if normalizedQuery == "" {
		normalizedQuery = textnorm.Normalize(query)
	}
	if accountID == "" || query == "" || normalizedQuery == "" {
		return api.HistoryEntry{}, api.ErrInvalidInput
	}
	now := s.nowMillis(nowMillis)
	termID, err := s.newUUID(now)
	if err != nil {
		return api.HistoryEntry{}, err
	}

	col := db.Collection(userHistoryCollection)
	var updated userHistoryDoc
	err = col.FindOneAndUpdate(
		ctx,
		bson.M{
			"accountId":       accountID,
			"normalizedQuery": normalizedQuery,
		},
		bson.M{
			"$set": bson.M{
				"query":     query,
				"updatedAt": now,
			},
			"$inc": bson.M{
				"searchCount": 1,
			},
			"$setOnInsert": bson.M{
				"termId":          termID,
				"accountId":       accountID,
				"normalizedQuery": normalizedQuery,
				"createdAt":       now,
			},
		},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&updated)
	if err != nil {
		return api.HistoryEntry{}, err
	}

	if maxPerUser > 0 {
		s.trimHistoryOverflow(ctx, col, accountID, maxPerUser)
	}
	return toAPIHistory(updated), nil
}

func (s *SearchStore) trimHistoryOverflow(ctx context.Context, col *mongo.Collection, accountID string, maxPerUser int) {
	cur, err := col.Find(
		ctx,
		bson.M{"accountId": accountID},
		options.Find().
			SetSort(bson.D{{Key: "updatedAt", Value: -1}, {Key: "termId", Value: -1}}).
			SetSkip(int64(maxPerUser)).
			SetProjection(bson.M{"termId": 1}),
	)
	if err != nil {
		return
	}
	defer func() {
		// Best-effort history cap trim cursor already scanned; closing error does not affect write result.
		_ = cur.Close(ctx)
	}()
	var overflow []struct {
		TermID string `bson:"termId"`
	}
	if err := cur.All(ctx, &overflow); err != nil || len(overflow) == 0 {
		return
	}
	ids := make([]string, 0, len(overflow))
	for _, row := range overflow {
		if row.TermID != "" {
			ids = append(ids, row.TermID)
		}
	}
	if len(ids) > 0 {
		_, _ = col.DeleteMany(ctx, bson.M{"accountId": accountID, "termId": bson.M{"$in": ids}})
	}
}

// ListHistory returns a user's recent search history ordered by updatedAt descending.
func (s *SearchStore) ListHistory(ctx context.Context, accountID string, limit int) ([]api.HistoryEntry, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return []api.HistoryEntry{}, nil
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	cur, err := db.Collection(userHistoryCollection).Find(
		ctx,
		bson.M{"accountId": accountID},
		options.Find().
			SetSort(bson.D{{Key: "updatedAt", Value: -1}, {Key: "termId", Value: -1}}).
			SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Read-only user history cursor already decoded; closing error does not affect returned slice.
		_ = cur.Close(ctx)
	}()
	var docs []userHistoryDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.HistoryEntry, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIHistory(d))
	}
	return out, nil
}

// DeleteHistoryByTermID removes one search history entry belonging to accountID.
func (s *SearchStore) DeleteHistoryByTermID(ctx context.Context, accountID, termID string) (bool, error) {
	db, err := s.database()
	if err != nil {
		return false, err
	}
	res, err := db.Collection(userHistoryCollection).DeleteOne(ctx, bson.M{
		"accountId": strings.TrimSpace(accountID),
		"termId":    strings.TrimSpace(termID),
	})
	if err != nil {
		return false, err
	}
	return res.DeletedCount > 0, nil
}

// ClearHistory removes all search history entries belonging to accountID.
func (s *SearchStore) ClearHistory(ctx context.Context, accountID string) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	_, err = db.Collection(userHistoryCollection).DeleteMany(ctx, bson.M{
		"accountId": strings.TrimSpace(accountID),
	})
	return err
}

// RecordHotEvent inserts an anti-spam deduplicated search event keyed uniquely on
// (bucketHour, normalizedQuery, actorKey). Returns (false, nil) on duplicate.
func (s *SearchStore) RecordHotEvent(ctx context.Context, ev api.HotEvent) (bool, error) {
	db, err := s.database()
	if err != nil {
		return false, err
	}
	norm := ev.NormalizedQuery
	if norm == "" {
		norm = textnorm.Normalize(ev.Query)
	}
	if norm == "" || strings.TrimSpace(ev.ActorKey) == "" {
		return false, nil
	}
	now := s.nowMillis(ev.CreatedAt)
	bucket := ev.BucketHour
	if bucket <= 0 {
		bucket = hotboard.TruncateHourUTC(now)
	}
	doc := hotEventDoc{
		BucketHour:      bucket,
		Query:           strings.TrimSpace(ev.Query),
		NormalizedQuery: norm,
		ActorKey:        strings.TrimSpace(ev.ActorKey),
		CreatedAt:       now,
		ExpiresAtDate:   time.UnixMilli(now).UTC().Add(hotEventRetentionDays * 24 * time.Hour),
	}
	_, err = db.Collection(hotEventsCollection).InsertOne(ctx, doc)
	if mongo.IsDuplicateKeyError(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// ListHotEventsSince reads anti-spam hot-search events with bucketHour >= minBucketHour.
func (s *SearchStore) ListHotEventsSince(ctx context.Context, minBucketHour int64, limit int) ([]api.HotEvent, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50000
	}
	cur, err := db.Collection(hotEventsCollection).Find(
		ctx,
		bson.M{"bucketHour": bson.M{"$gte": minBucketHour}},
		options.Find().
			SetSort(bson.D{{Key: "bucketHour", Value: -1}}).
			SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Read-only hot events cursor already decoded; closing error does not affect returned slice.
		_ = cur.Close(ctx)
	}()
	var docs []hotEventDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.HotEvent, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIHotEvent(d))
	}
	return out, nil
}

// ListHotBoard reads ranked hot-search terms from search-hot-board.
func (s *SearchStore) ListHotBoard(ctx context.Context, includeBlocked bool, limit int) ([]api.HotTerm, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	filter := bson.M{}
	if !includeBlocked {
		filter["blocked"] = false
	}
	cur, err := db.Collection(hotBoardCollection).Find(
		ctx,
		filter,
		options.Find().
			SetSort(bson.D{
				{Key: "blocked", Value: 1},
				{Key: "pinned", Value: -1},
				{Key: "pinOrder", Value: 1},
				{Key: "score", Value: -1},
				{Key: "normalizedQuery", Value: 1},
			}).
			SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Read-only hot board cursor already decoded; closing error does not affect returned slice.
		_ = cur.Close(ctx)
	}()
	var docs []hotTermDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.HotTerm, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIHotTerm(d))
	}
	return out, nil
}

// ReplaceComputedHotBoard writes the newly computed hot-search board snapshot while
// preserving curated entries supplied in computed.
func (s *SearchStore) ReplaceComputedHotBoard(ctx context.Context, computed []api.HotTerm, nowMillis int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	now := s.nowMillis(nowMillis)
	col := db.Collection(hotBoardCollection)
	return s.withTx(ctx, func(txCtx context.Context) error {
		keep := make([]string, 0, len(computed))
		models := make([]mongo.WriteModel, 0, len(computed))
		for _, t := range computed {
			norm := t.NormalizedQuery
			if norm == "" {
				norm = textnorm.Normalize(t.DisplayQuery)
			}
			if norm == "" {
				continue
			}
			t.NormalizedQuery = norm
			if strings.TrimSpace(t.DisplayQuery) == "" {
				t.DisplayQuery = norm
			}
			if t.UpdatedAt <= 0 {
				t.UpdatedAt = now
			}
			keep = append(keep, norm)
			doc := fromAPIHotTerm(t)
			models = append(models, mongo.NewReplaceOneModel().
				SetFilter(bson.M{"normalizedQuery": norm}).
				SetReplacement(doc).
				SetUpsert(true))
		}
		if len(models) > 0 {
			if _, err := col.BulkWrite(txCtx, models, options.BulkWrite().SetOrdered(false)); err != nil {
				return err
			}
		}
		// Prune stale uncurated terms no longer in the computed board.
		pruneFilter := bson.M{
			"pinned":  false,
			"blocked": false,
			"boost":   0,
		}
		if len(keep) > 0 {
			pruneFilter["normalizedQuery"] = bson.M{"$nin": keep}
		}
		_, err := col.DeleteMany(txCtx, pruneFilter)
		return err
	})
}

// ApplyHotTermMutations updates or removes curated pin/block/boost settings on search-hot-board.
func (s *SearchStore) ApplyHotTermMutations(ctx context.Context, mutations []api.HotTermMutation, nowMillis int64) ([]api.HotTerm, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	now := s.nowMillis(nowMillis)
	col := db.Collection(hotBoardCollection)
	for _, m := range mutations {
		norm := m.NormalizedQuery
		if norm == "" {
			norm = textnorm.Normalize(m.Query)
		}
		if norm == "" {
			continue
		}
		if m.Remove {
			if _, delErr := col.DeleteOne(ctx, bson.M{"normalizedQuery": norm}); delErr != nil {
				return nil, delErr
			}
			continue
		}
		var existing hotTermDoc
		findErr := col.FindOne(ctx, bson.M{"normalizedQuery": norm}).Decode(&existing)
		if findErr != nil && !errors.Is(findErr, mongo.ErrNoDocuments) {
			return nil, findErr
		}
		if errors.Is(findErr, mongo.ErrNoDocuments) {
			existing = hotTermDoc{
				NormalizedQuery: norm,
				DisplayQuery:    strings.TrimSpace(m.Query),
			}
		}
		if q := strings.TrimSpace(m.Query); q != "" {
			existing.DisplayQuery = q
		}
		if existing.DisplayQuery == "" {
			existing.DisplayQuery = norm
		}
		prevBoost := existing.Boost
		if m.Pinned != nil {
			existing.Pinned = *m.Pinned
		}
		if m.PinOrder != nil {
			existing.PinOrder = *m.PinOrder
		}
		if m.Blocked != nil {
			existing.Blocked = *m.Blocked
		}
		if m.Boost != nil {
			existing.Score = existing.Score - prevBoost + *m.Boost
			existing.Boost = *m.Boost
		}
		existing.UpdatedAt = now
		if _, repErr := col.ReplaceOne(
			ctx,
			bson.M{"normalizedQuery": norm},
			existing,
			options.Replace().SetUpsert(true),
		); repErr != nil {
			return nil, repErr
		}
	}
	return s.ListHotBoard(ctx, true, 200)
}

// ExportAccountData collects a user's personal search history for dataexport.sources@1.
func (s *SearchStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	history, err := s.ListHistory(ctx, accountID, 500)
	if err != nil {
		return api.ExportBundle{}, err
	}
	return api.ExportBundle{SearchHistory: history}, nil
}

// CleanupAccountData deletes a user's private search history and removes their actor key
// from hot-search event logs for accounts.cleanup@1.
func (s *SearchStore) CleanupAccountData(ctx context.Context, accountID string) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return nil
	}
	if _, err := db.Collection(userHistoryCollection).DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	_, err = db.Collection(hotEventsCollection).DeleteMany(ctx, bson.M{"actorKey": "acct:" + accountID})
	return err
}
