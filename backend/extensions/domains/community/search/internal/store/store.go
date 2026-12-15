package store

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/hotboard"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/textnorm"
)

const (
	hotEventRetentionDays = 30
	defaultDocScanLimit   = 1000
	maxDocScanLimit       = 5000
)

// SearchStore implements api.Store over the five private datastore collections owned by domains.search.
type SearchStore struct {
	Store  datastore.Store
	Clock  clock.Source
	Random io.Reader
}

func (s *SearchStore) ds() (datastore.Store, error) {
	if s == nil || s.Store == nil {
		return nil, api.ErrUnavailable
	}
	return s.Store, nil
}

func (s *SearchStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s != nil && s.Store != nil {
		return s.Store.WithinTx(ctx, fn)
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
	ds, err := s.ds()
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
	_, err = ds.Collection(documentsCollection).ReplaceOne(ctx, datastore.Eq("docKey", raw.DocKey), raw, true)
	return err
}

// DeleteDocument deletes one indexed document by kind and id.
func (s *SearchStore) DeleteDocument(ctx context.Context, kind, id string) (bool, error) {
	ds, err := s.ds()
	if err != nil {
		return false, err
	}
	docKey := api.MakeDocKey(kind, id)
	if docKey == "" {
		return false, api.ErrInvalidInput
	}
	deleted, err := ds.Collection(documentsCollection).DeleteOne(ctx, datastore.Eq("docKey", docKey))
	if err != nil {
		return false, err
	}
	return deleted > 0, nil
}

// GetDocument fetches one indexed document by kind and id.
func (s *SearchStore) GetDocument(ctx context.Context, kind, id string) (api.SearchDocument, bool, error) {
	ds, err := s.ds()
	if err != nil {
		return api.SearchDocument{}, false, err
	}
	docKey := api.MakeDocKey(kind, id)
	if docKey == "" {
		return api.SearchDocument{}, false, nil
	}
	var raw searchDocumentDoc
	err = ds.Collection(documentsCollection).FindOne(ctx, datastore.Eq("docKey", docKey), datastore.FindOneOptions{}, &raw)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.SearchDocument{}, false, nil
	}
	if err != nil {
		return api.SearchDocument{}, false, err
	}
	return toAPIDocument(raw), true, nil
}

// ListDocuments fetches bounded candidate documents matching structured metadata filters.
func (s *SearchStore) ListDocuments(ctx context.Context, f api.DocumentFilter) ([]api.SearchDocument, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	var clauses []datastore.Filter
	if len(f.Kinds) > 0 {
		clauses = append(clauses, datastore.In("kind", f.Kinds))
	}
	if f.AuthorUID != nil {
		clauses = append(clauses, datastore.Eq("authorUid", *f.AuthorUID))
	}
	if p := strings.ToLower(strings.TrimSpace(f.Partition)); p != "" {
		clauses = append(clauses, datastore.Eq("partition", p))
	}
	if sp := strings.ToLower(strings.TrimSpace(f.SubPartition)); sp != "" {
		clauses = append(clauses, datastore.Eq("subPartition", sp))
	}
	if f.HasSubtitles != nil {
		clauses = append(clauses, datastore.Eq("hasSubtitles", *f.HasSubtitles))
	}
	if f.MinDuration != nil {
		clauses = append(clauses, datastore.Gte("durationSeconds", *f.MinDuration))
	}
	if f.MaxDuration != nil {
		clauses = append(clauses, datastore.Lte("durationSeconds", *f.MaxDuration))
	}
	if f.PublishedFrom != nil {
		clauses = append(clauses, datastore.Gte("publishedAt", *f.PublishedFrom))
	}
	if f.PublishedTo != nil {
		clauses = append(clauses, datastore.Lte("publishedAt", *f.PublishedTo))
	}
	if f.RequireVector {
		clauses = append(clauses, datastore.Eq("hasEmbedding", true))
	}
	if f.RequireImage {
		clauses = append(clauses, datastore.Eq("hasImage", true))
	}

	limit := f.Limit
	if limit <= 0 {
		limit = defaultDocScanLimit
	}
	if limit > maxDocScanLimit {
		limit = maxDocScanLimit
	}

	var rawDocs []searchDocumentDoc
	if err := ds.Collection(documentsCollection).Find(
		ctx,
		datastore.And(clauses...),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("publishedAt"), datastore.Asc("docKey")},
			Limit: int64(limit),
		},
		&rawDocs,
	); err != nil {
		return nil, err
	}
	out := make([]api.SearchDocument, 0, len(rawDocs))
	for _, d := range rawDocs {
		out = append(out, toAPIDocument(d))
	}
	return out, nil
}

// ScanDocuments streams stored search projections in deterministic ascending docKey order
// for offline bulk reindexing without unbounded offset pagination.
func (s *SearchStore) ScanDocuments(ctx context.Context, kinds []string, afterDocKey string, limit int) ([]api.SearchDocument, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 1000 {
		limit = 250
	}
	var clauses []datastore.Filter
	if len(kinds) > 0 {
		clauses = append(clauses, datastore.In("kind", kinds))
	}
	if trimmed := strings.TrimSpace(afterDocKey); trimmed != "" {
		clauses = append(clauses, datastore.Gt("docKey", trimmed))
	}
	var rawDocs []searchDocumentDoc
	if err := ds.Collection(documentsCollection).Find(
		ctx,
		datastore.And(clauses...),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Asc("docKey")},
			Limit: int64(limit),
		},
		&rawDocs,
	); err != nil {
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
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	filter := datastore.All()
	if onlyEnabled {
		filter = datastore.Eq("enabled", true)
	}
	var docs []synonymGroupDoc
	if err := ds.Collection(synonymsCollection).Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort: []datastore.SortField{datastore.Asc("groupId")},
		},
		&docs,
	); err != nil {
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
	ds, err := s.ds()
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

	col := ds.Collection(synonymsCollection)
	err = s.withTx(ctx, func(txCtx context.Context) error {
		if _, delErr := col.DeleteMany(txCtx, datastore.All()); delErr != nil {
			return delErr
		}
		if len(docs) > 0 {
			if insErr := col.InsertMany(txCtx, docs, true); insErr != nil {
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
	ds, err := s.ds()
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

	col := ds.Collection(userHistoryCollection)
	var updated userHistoryDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("accountId", accountID),
			datastore.Eq("normalizedQuery", normalizedQuery),
		),
		datastore.NewMutation().
			Set("query", query).
			Set("updatedAt", now).
			Inc("searchCount", int64(1)).
			SetOnInsert("termId", termID).
			SetOnInsert("accountId", accountID).
			SetOnInsert("normalizedQuery", normalizedQuery).
			SetOnInsert("createdAt", now),
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&updated,
	)
	if err != nil {
		return api.HistoryEntry{}, err
	}

	if maxPerUser > 0 {
		s.trimHistoryOverflow(ctx, col, accountID, maxPerUser)
	}
	return toAPIHistory(updated), nil
}

func (s *SearchStore) trimHistoryOverflow(ctx context.Context, col datastore.Collection, accountID string, maxPerUser int) {
	var overflow []struct {
		TermID string `store:"termId"`
	}
	if err := col.Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{
			Sort:       []datastore.SortField{datastore.Desc("updatedAt"), datastore.Desc("termId")},
			Skip:       int64(maxPerUser),
			Projection: []string{"termId"},
		},
		&overflow,
	); err != nil || len(overflow) == 0 {
		return
	}
	ids := make([]string, 0, len(overflow))
	for _, row := range overflow {
		if row.TermID != "" {
			ids = append(ids, row.TermID)
		}
	}
	if len(ids) > 0 {
		_, _ = col.DeleteMany(ctx, datastore.And(
			datastore.Eq("accountId", accountID),
			datastore.In("termId", ids),
		))
	}
}

// ListHistory returns a user's recent search history ordered by updatedAt descending.
func (s *SearchStore) ListHistory(ctx context.Context, accountID string, limit int) ([]api.HistoryEntry, error) {
	ds, err := s.ds()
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
	var docs []userHistoryDoc
	if err := ds.Collection(userHistoryCollection).Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("updatedAt"), datastore.Desc("termId")},
			Limit: int64(limit),
		},
		&docs,
	); err != nil {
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
	ds, err := s.ds()
	if err != nil {
		return false, err
	}
	deleted, err := ds.Collection(userHistoryCollection).DeleteOne(ctx, datastore.And(
		datastore.Eq("accountId", strings.TrimSpace(accountID)),
		datastore.Eq("termId", strings.TrimSpace(termID)),
	))
	if err != nil {
		return false, err
	}
	return deleted > 0, nil
}

// ClearHistory removes all search history entries belonging to accountID.
func (s *SearchStore) ClearHistory(ctx context.Context, accountID string) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	_, err = ds.Collection(userHistoryCollection).DeleteMany(ctx, datastore.Eq("accountId", strings.TrimSpace(accountID)))
	return err
}

// RecordHotEvent inserts an anti-spam deduplicated search event keyed uniquely on
// (bucketHour, normalizedQuery, actorKey). Returns (false, nil) on duplicate.
func (s *SearchStore) RecordHotEvent(ctx context.Context, ev api.HotEvent) (bool, error) {
	ds, err := s.ds()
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
	err = ds.Collection(hotEventsCollection).InsertOne(ctx, doc)
	if errors.Is(err, datastore.ErrDuplicateKey) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// ListHotEventsSince reads anti-spam hot-search events with bucketHour >= minBucketHour.
func (s *SearchStore) ListHotEventsSince(ctx context.Context, minBucketHour int64, limit int) ([]api.HotEvent, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50000
	}
	var docs []hotEventDoc
	if err := ds.Collection(hotEventsCollection).Find(
		ctx,
		datastore.Gte("bucketHour", minBucketHour),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("bucketHour")},
			Limit: int64(limit),
		},
		&docs,
	); err != nil {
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
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	filter := datastore.All()
	if !includeBlocked {
		filter = datastore.Eq("blocked", false)
	}
	var docs []hotTermDoc
	if err := ds.Collection(hotBoardCollection).Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort: []datastore.SortField{
				datastore.Asc("blocked"),
				datastore.Desc("pinned"),
				datastore.Asc("pinOrder"),
				datastore.Desc("score"),
				datastore.Asc("normalizedQuery"),
			},
			Limit: int64(limit),
		},
		&docs,
	); err != nil {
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
	ds, err := s.ds()
	if err != nil {
		return err
	}
	now := s.nowMillis(nowMillis)
	col := ds.Collection(hotBoardCollection)
	return s.withTx(ctx, func(txCtx context.Context) error {
		keep := make([]string, 0, len(computed))
		ops := make([]datastore.BulkOp, 0, len(computed))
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
			ops = append(ops, datastore.BulkOp{
				Kind:   datastore.BulkReplaceOne,
				Filter: datastore.Eq("normalizedQuery", norm),
				Doc:    doc,
				Upsert: true,
			})
		}
		if len(ops) > 0 {
			if _, err := col.BulkWrite(txCtx, ops, false); err != nil {
				return err
			}
		}
		// Prune stale uncurated terms no longer in the computed board.
		pruneClauses := []datastore.Filter{
			datastore.Eq("pinned", false),
			datastore.Eq("blocked", false),
			datastore.Eq("boost", float64(0)),
		}
		if len(keep) > 0 {
			pruneClauses = append(pruneClauses, datastore.Nin("normalizedQuery", keep))
		}
		_, err := col.DeleteMany(txCtx, datastore.And(pruneClauses...))
		return err
	})
}

// ApplyHotTermMutations updates or removes curated pin/block/boost settings on search-hot-board.
func (s *SearchStore) ApplyHotTermMutations(ctx context.Context, mutations []api.HotTermMutation, nowMillis int64) ([]api.HotTerm, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	now := s.nowMillis(nowMillis)
	col := ds.Collection(hotBoardCollection)
	for _, m := range mutations {
		norm := m.NormalizedQuery
		if norm == "" {
			norm = textnorm.Normalize(m.Query)
		}
		if norm == "" {
			continue
		}
		if m.Remove {
			if _, delErr := col.DeleteOne(ctx, datastore.Eq("normalizedQuery", norm)); delErr != nil {
				return nil, delErr
			}
			continue
		}
		var existing hotTermDoc
		findErr := col.FindOne(ctx, datastore.Eq("normalizedQuery", norm), datastore.FindOneOptions{}, &existing)
		if findErr != nil && !errors.Is(findErr, datastore.ErrNotFound) {
			return nil, findErr
		}
		if errors.Is(findErr, datastore.ErrNotFound) {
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
		if _, repErr := col.ReplaceOne(ctx, datastore.Eq("normalizedQuery", norm), existing, true); repErr != nil {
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
	ds, err := s.ds()
	if err != nil {
		return err
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return nil
	}
	if _, err := ds.Collection(userHistoryCollection).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	_, err = ds.Collection(hotEventsCollection).DeleteMany(ctx, datastore.Eq("actorKey", "acct:"+accountID))
	return err
}
