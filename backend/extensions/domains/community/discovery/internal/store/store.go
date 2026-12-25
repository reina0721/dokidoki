package store

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/ranking"
)

// DiscoveryStore implements api.Store, api.Partitions, and api.Catalog over the
// nine datastore collections exclusively owned by domains.discovery.
type DiscoveryStore struct {
	Store  datastore.Store
	Clock  clock.Source
	Random io.Reader
}

func (s *DiscoveryStore) ds() (datastore.Store, error) {
	if s == nil || s.Store == nil {
		return nil, errors.New("discovery datastore unavailable")
	}
	return s.Store, nil
}

func (s *DiscoveryStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s != nil && s.Store != nil {
		return s.Store.WithinTx(ctx, fn)
	}
	return fn(ctx)
}

func (s *DiscoveryStore) nowMillis(explicit int64) int64 {
	if explicit > 0 {
		return explicit
	}
	return clock.Now(s.Clock).UnixMilli()
}

func (s *DiscoveryStore) newUUID(nowMillis int64) (string, error) {
	return entropy.UUIDv7At(entropy.Reader(s.Random), time.UnixMilli(nowMillis))
}

func (s *DiscoveryStore) ensureSeededPartitions(ctx context.Context, ds datastore.Store) error {
	col := ds.Collection(partitionsCollection)
	count, err := col.Count(ctx, datastore.All())
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	now := s.nowMillis(0)
	seeds := DefaultSeedPartitions(now)
	ops := make([]datastore.BulkOp, 0, len(seeds))
	for _, p := range seeds {
		doc := fromAPIPartition(p)
		mut := datastore.NewMutation().
			SetOnInsert("slug", doc.Slug).
			SetOnInsert("level", doc.Level).
			SetOnInsert("titles", doc.Titles).
			SetOnInsert("sortOrder", doc.SortOrder).
			SetOnInsert("visible", doc.Visible).
			SetOnInsert("ageRating", doc.AgeRating).
			SetOnInsert("createdAt", doc.CreatedAt).
			SetOnInsert("updatedAt", doc.UpdatedAt)
		if doc.ParentSlug != "" {
			mut = mut.SetOnInsert("parentSlug", doc.ParentSlug)
		}
		if doc.Description != "" {
			mut = mut.SetOnInsert("description", doc.Description)
		}
		if doc.Icon != "" {
			mut = mut.SetOnInsert("icon", doc.Icon)
		}
		ops = append(ops, datastore.BulkOp{
			Kind:     datastore.BulkUpdateOne,
			Filter:   datastore.Eq("slug", doc.Slug),
			Mutation: mut,
			Upsert:   true,
		})
	}
	_, err = col.BulkWrite(ctx, ops, false)
	return err
}

// ValidatePartition implements api.Partitions (discovery.partitions@1).
func (s *DiscoveryStore) ValidatePartition(ctx context.Context, partitionSlug, subPartitionSlug string) (bool, error) {
	pSlug := strings.TrimSpace(partitionSlug)
	spSlug := strings.TrimSpace(subPartitionSlug)
	if pSlug == "" {
		return spSlug == "", nil
	}
	ds, err := s.ds()
	if err != nil {
		return false, err
	}
	if err := s.ensureSeededPartitions(ctx, ds); err != nil {
		return false, err
	}
	var parent partitionDoc
	err = ds.Collection(partitionsCollection).FindOne(ctx, datastore.And(
		datastore.Eq("slug", pSlug),
		datastore.Eq("level", 1),
		datastore.Eq("visible", true),
	), datastore.FindOneOptions{}, &parent)
	if errors.Is(err, datastore.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if spSlug == "" {
		return true, nil
	}
	var child partitionDoc
	err = ds.Collection(partitionsCollection).FindOne(ctx, datastore.And(
		datastore.Eq("slug", spSlug),
		datastore.Eq("parentSlug", pSlug),
		datastore.Eq("level", 2),
		datastore.Eq("visible", true),
	), datastore.FindOneOptions{}, &child)
	if errors.Is(err, datastore.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// GetPartitionBySlug implements api.Partitions (discovery.partitions@1).
func (s *DiscoveryStore) GetPartitionBySlug(ctx context.Context, slug string) (api.PartitionInfo, bool, error) {
	p, err := s.GetPartition(ctx, slug)
	if errors.Is(err, api.ErrPartitionNotFound) {
		return api.PartitionInfo{}, false, nil
	}
	if err != nil {
		return api.PartitionInfo{}, false, err
	}
	return toPartitionInfo(p), true, nil
}

// ListVisiblePartitions implements api.Partitions (discovery.partitions@1).
func (s *DiscoveryStore) ListVisiblePartitions(ctx context.Context) ([]api.PartitionInfo, error) {
	rows, err := s.ListPartitions(ctx, false)
	if err != nil {
		return nil, err
	}
	out := make([]api.PartitionInfo, 0, len(rows))
	for _, r := range rows {
		out = append(out, toPartitionInfo(r))
	}
	return out, nil
}

// ListPartitions returns all partitions (or visible-only), seeding built-in defaults when empty.
func (s *DiscoveryStore) ListPartitions(ctx context.Context, includeHidden bool) ([]api.Partition, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	if err := s.ensureSeededPartitions(ctx, ds); err != nil {
		return nil, err
	}
	filter := datastore.All()
	if !includeHidden {
		filter = datastore.Eq("visible", true)
	}
	var docs []partitionDoc
	if err := ds.Collection(partitionsCollection).Find(ctx, filter, datastore.FindOptions{
		Sort: []datastore.SortField{
			datastore.Asc("level"),
			datastore.Asc("sortOrder"),
			datastore.Asc("slug"),
		},
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.Partition, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIPartition(d))
	}
	return out, nil
}

// GetPartition fetches one partition by slug.
func (s *DiscoveryStore) GetPartition(ctx context.Context, slug string) (api.Partition, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Partition{}, err
	}
	if err := s.ensureSeededPartitions(ctx, ds); err != nil {
		return api.Partition{}, err
	}
	var doc partitionDoc
	err = ds.Collection(partitionsCollection).FindOne(ctx, datastore.Eq("slug", strings.TrimSpace(slug)), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Partition{}, api.ErrPartitionNotFound
	}
	if err != nil {
		return api.Partition{}, err
	}
	return toAPIPartition(doc), nil
}

// CreatePartition inserts a new level-1 or level-2 partition, enforcing parent validity and slug uniqueness.
func (s *DiscoveryStore) CreatePartition(ctx context.Context, p api.Partition) (api.Partition, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Partition{}, err
	}
	if err := s.ensureSeededPartitions(ctx, ds); err != nil {
		return api.Partition{}, err
	}
	now := s.nowMillis(p.CreatedAt)
	p.CreatedAt = now
	p.UpdatedAt = now
	if p.AgeRating == "" {
		p.AgeRating = "all"
	}
	col := ds.Collection(partitionsCollection)
	if p.Level == 2 {
		var parent partitionDoc
		err := col.FindOne(ctx, datastore.And(
			datastore.Eq("slug", p.ParentSlug),
			datastore.Eq("level", 1),
		), datastore.FindOneOptions{}, &parent)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.Partition{}, api.ErrParentPartitionBad
		}
		if err != nil {
			return api.Partition{}, err
		}
	} else {
		p.Level = 1
		p.ParentSlug = ""
	}
	err = col.InsertOne(ctx, fromAPIPartition(p))
	if errors.Is(err, datastore.ErrDuplicateKey) {
		return api.Partition{}, api.ErrPartitionSlugTaken
	}
	if err != nil {
		return api.Partition{}, err
	}
	return p, nil
}

// UpdatePartition updates mutable metadata fields on an existing partition.
func (s *DiscoveryStore) UpdatePartition(ctx context.Context, slug string, patch api.PartitionPatch) (api.Partition, error) {
	ds, err := s.ds()
	if err != nil {
		return api.Partition{}, err
	}
	col := ds.Collection(partitionsCollection)
	var existing partitionDoc
	err = col.FindOne(ctx, datastore.Eq("slug", slug), datastore.FindOneOptions{}, &existing)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Partition{}, api.ErrPartitionNotFound
	}
	if err != nil {
		return api.Partition{}, err
	}

	mut := datastore.NewMutation().Set("updatedAt", s.nowMillis(patch.UpdatedAt))
	if patch.ParentSlug != nil {
		newParent := strings.TrimSpace(*patch.ParentSlug)
		if newParent == "" {
			mut = mut.Set("parentSlug", "").Set("level", 1)
		} else {
			if newParent == slug {
				return api.Partition{}, api.ErrParentPartitionBad
			}
			var parent partitionDoc
			if pErr := col.FindOne(ctx, datastore.And(
				datastore.Eq("slug", newParent),
				datastore.Eq("level", 1),
			), datastore.FindOneOptions{}, &parent); errors.Is(pErr, datastore.ErrNotFound) {
				return api.Partition{}, api.ErrParentPartitionBad
			} else if pErr != nil {
				return api.Partition{}, pErr
			}
			mut = mut.Set("parentSlug", newParent).Set("level", 2)
		}
	}
	if patch.Titles != nil {
		mut = mut.Set("titles", patch.Titles)
	}
	if patch.Description != nil {
		mut = mut.Set("description", *patch.Description)
	}
	if patch.Icon != nil {
		mut = mut.Set("icon", *patch.Icon)
	}
	if patch.SortOrder != nil {
		mut = mut.Set("sortOrder", *patch.SortOrder)
	}
	if patch.Visible != nil {
		mut = mut.Set("visible", *patch.Visible)
	}
	if patch.AgeRating != nil {
		mut = mut.Set("ageRating", *patch.AgeRating)
	}

	var updated partitionDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.Eq("slug", slug),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Partition{}, api.ErrPartitionNotFound
	}
	if err != nil {
		return api.Partition{}, err
	}
	return toAPIPartition(updated), nil
}

// DeletePartition deletes a partition after ensuring no child sub-partitions reference it.
func (s *DiscoveryStore) DeletePartition(ctx context.Context, slug string) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	col := ds.Collection(partitionsCollection)
	children, err := col.Count(ctx, datastore.Eq("parentSlug", slug))
	if err != nil {
		return err
	}
	if children > 0 {
		return api.ErrPartitionHasChildren
	}
	deleted, err := col.DeleteOne(ctx, datastore.Eq("slug", slug))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrPartitionNotFound
	}
	return nil
}

// UpsertCatalogItem implements api.Catalog (discovery.catalog@1).
func (s *DiscoveryStore) UpsertCatalogItem(ctx context.Context, in api.CatalogItemInput) error {
	now := s.nowMillis(0)
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = api.ItemStatusActive
	}
	ageRating := strings.TrimSpace(in.AgeRating)
	if ageRating == "" {
		ageRating = "all"
	}
	pubAt := in.PublishedAt
	if pubAt <= 0 {
		pubAt = now
	}
	_, err := s.UpsertItem(ctx, api.DiscoveryItem{
		ItemKey:         api.MakeItemKey(in.Kind, in.TargetID),
		Kind:            in.Kind,
		TargetID:        in.TargetID,
		ShortCode:       in.ShortCode,
		Title:           in.Title,
		Summary:         in.Summary,
		CoverURL:        in.CoverURL,
		AuthorAccountID: in.AuthorAccountID,
		AuthorUID:       in.AuthorUID,
		AuthorFollowers: in.AuthorFollowers,
		Partition:       in.Partition,
		SubPartition:    in.SubPartition,
		Tags:            in.Tags,
		Topics:          in.Topics,
		AgeRating:       ageRating,
		YouthApproved:   in.YouthApproved,
		Status:          status,
		Views:           in.Views,
		Likes:           in.Likes,
		Coins:           in.Coins,
		Favorites:       in.Favorites,
		Comments:        in.Comments,
		Reposts:         in.Reposts,
		DemotionFactor:  in.DemotionFactor,
		PublishedAt:     pubAt,
		UpdatedAt:       now,
	})
	return err
}

// RemoveCatalogItem implements api.Catalog (discovery.catalog@1).
func (s *DiscoveryStore) RemoveCatalogItem(ctx context.Context, kind, targetID string) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	_, err = ds.Collection(itemsCollection).DeleteOne(ctx, datastore.Eq("itemKey", api.MakeItemKey(kind, targetID)))
	return err
}

// DeleteItem deletes one discovery candidate item and returns ErrItemNotFound if missing.
func (s *DiscoveryStore) DeleteItem(ctx context.Context, kind, targetID string) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	deleted, err := ds.Collection(itemsCollection).DeleteOne(ctx, datastore.Eq("itemKey", api.MakeItemKey(kind, targetID)))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrItemNotFound
	}
	return nil
}

// UpsertItem upserts a normalized work into discovery-items and refreshes its baseline hotScore.
func (s *DiscoveryStore) UpsertItem(ctx context.Context, item api.DiscoveryItem) (api.DiscoveryItem, error) {
	ds, err := s.ds()
	if err != nil {
		return api.DiscoveryItem{}, err
	}
	now := s.nowMillis(item.UpdatedAt)
	if item.ItemKey == "" {
		item.ItemKey = api.MakeItemKey(item.Kind, item.TargetID)
	}
	if item.Status == "" {
		item.Status = api.ItemStatusActive
	}
	if item.AgeRating == "" {
		item.AgeRating = "all"
	}
	if item.PublishedAt <= 0 {
		item.PublishedAt = now
	}
	item.UpdatedAt = now
	if item.HotScore == 0 {
		item.HotScore = ranking.HotScore(item, config.Defaults(), now)
	}
	doc := fromAPIItem(item)
	_, err = ds.Collection(itemsCollection).ReplaceOne(ctx, datastore.Eq("itemKey", doc.ItemKey), doc, true)
	if err != nil {
		return api.DiscoveryItem{}, err
	}
	return item, nil
}

// GetItem looks up a discovery item by exact kind and targetId.
func (s *DiscoveryStore) GetItem(ctx context.Context, kind, targetID string) (api.DiscoveryItem, error) {
	ds, err := s.ds()
	if err != nil {
		return api.DiscoveryItem{}, err
	}
	var doc itemDoc
	err = ds.Collection(itemsCollection).FindOne(ctx, datastore.Eq("itemKey", api.MakeItemKey(kind, targetID)), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.DiscoveryItem{}, api.ErrItemNotFound
	}
	if err != nil {
		return api.DiscoveryItem{}, err
	}
	return toAPIItem(doc), nil
}

// GetItemByRef looks up a discovery item by kind and either targetId or shortCode.
func (s *DiscoveryStore) GetItemByRef(ctx context.Context, kind, ref string) (api.DiscoveryItem, error) {
	ds, err := s.ds()
	if err != nil {
		return api.DiscoveryItem{}, err
	}
	cleanRef := strings.TrimSpace(ref)
	var doc itemDoc
	err = ds.Collection(itemsCollection).FindOne(ctx, datastore.And(
		datastore.Eq("kind", kind),
		datastore.Or(
			datastore.Eq("targetId", cleanRef),
			datastore.Eq("shortCode", cleanRef),
		),
	), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.DiscoveryItem{}, api.ErrItemNotFound
	}
	if err != nil {
		return api.DiscoveryItem{}, err
	}
	return toAPIItem(doc), nil
}

// BatchGetItems fetches multiple items by canonical itemKey.
func (s *DiscoveryStore) BatchGetItems(ctx context.Context, itemKeys []string) (map[string]api.DiscoveryItem, error) {
	out := make(map[string]api.DiscoveryItem, len(itemKeys))
	if len(itemKeys) == 0 {
		return out, nil
	}
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	var docs []itemDoc
	if err := ds.Collection(itemsCollection).Find(ctx, datastore.In("itemKey", itemKeys), datastore.FindOptions{}, &docs); err != nil {
		return nil, err
	}
	for _, d := range docs {
		out[d.ItemKey] = toAPIItem(d)
	}
	return out, nil
}

// ListCandidateItems lists active discovery items matching the requested query bounds.
func (s *DiscoveryStore) ListCandidateItems(ctx context.Context, q api.ItemQuery) ([]api.DiscoveryItem, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	clauses := []datastore.Filter{datastore.Eq("status", api.ItemStatusActive)}
	if q.Kind != "" {
		clauses = append(clauses, datastore.Eq("kind", q.Kind))
	}
	if q.Partition != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Eq("partition", q.Partition),
			datastore.Eq("subPartition", q.Partition),
		))
	}
	if q.SubPartition != "" {
		clauses = append(clauses, datastore.Eq("subPartition", q.SubPartition))
	}
	if q.MaxFollowers != nil {
		clauses = append(clauses, datastore.Lte("authorFollowers", *q.MaxFollowers))
	}
	if q.MinPublished > 0 {
		clauses = append(clauses, datastore.Gte("publishedAt", q.MinPublished))
	}
	if q.YouthOnly {
		clauses = append(clauses, datastore.Eq("youthApproved", true), datastore.Eq("ageRating", "all"))
	}
	if len(q.ExcludeKeys) > 0 {
		clauses = append(clauses, datastore.Nin("itemKey", q.ExcludeKeys))
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 200
	}
	sortSpec := []datastore.SortField{datastore.Desc("publishedAt"), datastore.Asc("itemKey")}
	if q.SortByHot {
		sortSpec = []datastore.SortField{datastore.Desc("hotScore"), datastore.Desc("publishedAt")}
	}
	var docs []itemDoc
	if err := ds.Collection(itemsCollection).Find(ctx, datastore.And(clauses...), datastore.FindOptions{
		Sort:  sortSpec,
		Limit: int64(limit),
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.DiscoveryItem, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIItem(d))
	}
	return out, nil
}

// ListAdminItems returns paginated discovery catalog items across all statuses for admin curation.
func (s *DiscoveryStore) ListAdminItems(ctx context.Context, q api.AdminItemQuery) ([]api.DiscoveryItem, int64, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, 0, err
	}
	page := q.Page
	if page < 1 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	var clauses []datastore.Filter
	if q.Kind != "" {
		clauses = append(clauses, datastore.Eq("kind", q.Kind))
	}
	if q.Partition != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Eq("partition", q.Partition),
			datastore.Eq("subPartition", q.Partition),
		))
	}
	if q.Status != "" && q.Status != "all" {
		clauses = append(clauses, datastore.Eq("status", q.Status))
	}
	if trimmed := strings.TrimSpace(q.Query); trimmed != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", trimmed, true),
			datastore.Contains("targetId", trimmed, true),
			datastore.Contains("shortCode", trimmed, true),
		))
	}
	filter := datastore.All()
	if len(clauses) > 0 {
		filter = datastore.And(clauses...)
	}
	col := ds.Collection(itemsCollection)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var docs []itemDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("updatedAt"), datastore.Asc("itemKey")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.DiscoveryItem, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIItem(d))
	}
	return out, total, nil
}

// RecordSignal persists an interaction, updates item engagement counters, and increments the hourly snapshot delta.
func (s *DiscoveryStore) RecordSignal(ctx context.Context, inter api.Interaction) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	now := s.nowMillis(inter.CreatedAt)
	if inter.ItemKey == "" {
		inter.ItemKey = api.MakeItemKey(inter.Kind, inter.TargetID)
	}
	if inter.Weight <= 0 {
		inter.Weight = ranking.SignalWeight(inter.Signal)
	}
	inter.CreatedAt = now

	// Hydrate partition & tags from discovery-items when omitted by caller.
	var item itemDoc
	itemFound := false
	if err := ds.Collection(itemsCollection).FindOne(ctx, datastore.Eq("itemKey", inter.ItemKey), datastore.FindOneOptions{}, &item); err == nil {
		itemFound = true
		if inter.Partition == "" {
			inter.Partition = item.Partition
		}
		if inter.SubPartition == "" {
			inter.SubPartition = item.SubPartition
		}
		if len(inter.Tags) == 0 {
			inter.Tags = slices.Clone(item.Tags)
		}
	}

	doc := interactionDoc{
		AccountID:    inter.AccountID,
		ItemKey:      inter.ItemKey,
		Kind:         inter.Kind,
		TargetID:     inter.TargetID,
		Signal:       inter.Signal,
		Weight:       inter.Weight,
		Partition:    inter.Partition,
		SubPartition: inter.SubPartition,
		Tags:         inter.Tags,
		CreatedAt:    now,
	}
	if err := ds.Collection(interactionsCollection).InsertOne(ctx, doc); err != nil {
		return err
	}

	// Update candidate counter and hourly velocity snapshot delta for engagement signals.
	itemMut := datastore.NewMutation()
	snapMut := datastore.NewMutation()
	defCfg := config.Defaults()
	var velDelta float64
	switch inter.Signal {
	case api.SignalClick:
		itemMut = itemMut.Inc("views", int64(1))
		snapMut = snapMut.Inc("views", int64(1)).Inc("deltaViews", int64(1))
		velDelta = defCfg.ViewWeight
	case api.SignalLike:
		itemMut = itemMut.Inc("likes", int64(1))
		snapMut = snapMut.Inc("likes", int64(1)).Inc("deltaLikes", int64(1))
		velDelta = defCfg.LikeWeight
	case api.SignalCoin:
		itemMut = itemMut.Inc("coins", int64(1))
		snapMut = snapMut.Inc("coins", int64(1)).Inc("deltaCoins", int64(1))
		velDelta = defCfg.CoinWeight
	case api.SignalFavorite:
		itemMut = itemMut.Inc("favorites", int64(1))
		snapMut = snapMut.Inc("favorites", int64(1)).Inc("deltaFavorites", int64(1))
		velDelta = defCfg.FavoriteWeight
	}
	if !itemMut.IsEmpty() && itemFound {
		if _, err := ds.Collection(itemsCollection).UpdateOne(
			ctx,
			datastore.Eq("itemKey", inter.ItemKey),
			itemMut.Set("updatedAt", now),
			false,
		); err != nil {
			return err
		}
	}
	if velDelta > 0 {
		hourBucket := ranking.TruncateHourUTC(now)
		snapMut = snapMut.
			Inc("velocityScore", velDelta).
			Set("kind", inter.Kind).
			Set("targetId", inter.TargetID).
			Set("partition", inter.Partition).
			Set("updatedAt", now)
		if _, err := ds.Collection(hourlySnapshotsCollection).UpdateOne(
			ctx,
			datastore.And(datastore.Eq("itemKey", inter.ItemKey), datastore.Eq("hourBucket", hourBucket)),
			snapMut,
			true,
		); err != nil {
			return err
		}
	}
	return nil
}

// ListUserInteractions fetches a user's most recent interaction signals.
func (s *DiscoveryStore) ListUserInteractions(ctx context.Context, accountID string, limit int) ([]api.Interaction, error) {
	if accountID == "" {
		return nil, nil
	}
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 100
	}
	var docs []interactionDoc
	if err := ds.Collection(interactionsCollection).Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt")},
			Limit: int64(limit),
		},
		&docs,
	); err != nil {
		return nil, err
	}
	out := make([]api.Interaction, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIInteraction(d))
	}
	return out, nil
}

// ListItemCoInteractions finds peer users who interacted with itemKeys and returns their recent interactions
// for item-based collaborative filtering and co-consumption related recall.
func (s *DiscoveryStore) ListItemCoInteractions(ctx context.Context, itemKeys []string, excludeAccountID string, limit int) ([]api.Interaction, error) {
	if len(itemKeys) == 0 {
		return nil, nil
	}
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 500
	}
	col := ds.Collection(interactionsCollection)
	seedClauses := []datastore.Filter{datastore.In("itemKey", itemKeys)}
	if excludeAccountID != "" {
		seedClauses = append(seedClauses, datastore.Ne("accountId", excludeAccountID))
	}
	var seedDocs []interactionDoc
	if err := col.Find(ctx, datastore.And(seedClauses...), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt")},
		Limit: 200,
	}, &seedDocs); err != nil {
		return nil, err
	}
	peerSet := make(map[string]bool)
	peers := make([]string, 0, 50)
	for _, d := range seedDocs {
		if d.AccountID == "" || d.AccountID == excludeAccountID || peerSet[d.AccountID] {
			continue
		}
		peerSet[d.AccountID] = true
		peers = append(peers, d.AccountID)
		if len(peers) >= 50 {
			break
		}
	}
	if len(peers) == 0 {
		return nil, nil
	}

	var peerDocs []interactionDoc
	if err := col.Find(ctx, datastore.In("accountId", peers), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt")},
		Limit: int64(limit),
	}, &peerDocs); err != nil {
		return nil, err
	}
	out := make([]api.Interaction, 0, len(peerDocs))
	for _, d := range peerDocs {
		out = append(out, toAPIInteraction(d))
	}
	return out, nil
}

// ListRecentExposures returns itemKeys served to accountID since sinceMillis.
func (s *DiscoveryStore) ListRecentExposures(ctx context.Context, accountID string, sinceMillis int64) ([]string, error) {
	if accountID == "" {
		return nil, nil
	}
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	var docs []exposureDoc
	if err := ds.Collection(exposuresCollection).Find(
		ctx,
		datastore.And(
			datastore.Eq("accountId", accountID),
			datastore.Gte("servedAt", sinceMillis),
		),
		datastore.FindOptions{
			Projection: []string{"itemKey"},
			Limit:      2000,
		},
		&docs,
	); err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(docs))
	for _, d := range docs {
		if d.ItemKey != "" {
			keys = append(keys, d.ItemKey)
		}
	}
	return keys, nil
}

// RecordExposures upserts newly served exposure entries with TTL expiration timestamps.
func (s *DiscoveryStore) RecordExposures(ctx context.Context, exposures []api.Exposure) error {
	if len(exposures) == 0 {
		return nil
	}
	ds, err := s.ds()
	if err != nil {
		return err
	}
	ops := make([]datastore.BulkOp, 0, len(exposures))
	for _, e := range exposures {
		if e.AccountID == "" || e.ItemKey == "" {
			continue
		}
		doc := exposureDoc{
			AccountID:     e.AccountID,
			ItemKey:       e.ItemKey,
			ServedAt:      e.ServedAt,
			ExpiresAt:     e.ExpiresAt,
			ExpiresAtDate: time.UnixMilli(e.ExpiresAt).UTC(),
		}
		ops = append(ops, datastore.BulkOp{
			Kind: datastore.BulkReplaceOne,
			Filter: datastore.And(
				datastore.Eq("accountId", doc.AccountID),
				datastore.Eq("itemKey", doc.ItemKey),
			),
			Doc:    doc,
			Upsert: true,
		})
	}
	if len(ops) == 0 {
		return nil
	}
	_, err = ds.Collection(exposuresCollection).BulkWrite(ctx, ops, false)
	return err
}

// CreateNegativeSignal writes a real-time negative feedback signal to user-negative-signals.
func (s *DiscoveryStore) CreateNegativeSignal(ctx context.Context, sig api.NegativeSignal) (api.NegativeSignal, error) {
	ds, err := s.ds()
	if err != nil {
		return api.NegativeSignal{}, err
	}
	now := s.nowMillis(sig.CreatedAt)
	sig.CreatedAt = now
	if sig.FeedbackID == "" {
		id, err := s.newUUID(now)
		if err != nil {
			return api.NegativeSignal{}, err
		}
		sig.FeedbackID = id
	}
	doc := negativeSignalDoc{
		FeedbackID:      sig.FeedbackID,
		AccountID:       sig.AccountID,
		Action:          sig.Action,
		TargetKind:      sig.TargetKind,
		TargetID:        sig.TargetID,
		AuthorAccountID: sig.AuthorAccountID,
		AuthorUID:       sig.AuthorUID,
		Tag:             sig.Tag,
		Topic:           sig.Topic,
		CreatedAt:       now,
	}
	if err := ds.Collection(negativeSignalsCollection).InsertOne(ctx, doc); err != nil {
		return api.NegativeSignal{}, err
	}
	return sig, nil
}

// ListNegativeSignals returns paginated negative feedback rules owned by accountID.
func (s *DiscoveryStore) ListNegativeSignals(ctx context.Context, accountID string, page, pageSize int) ([]api.NegativeSignal, int64, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, 0, err
	}
	col := ds.Collection(negativeSignalsCollection)
	filter := datastore.Eq("accountId", accountID)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	skip := int64(max(page-1, 0)) * int64(pageSize)
	var docs []negativeSignalDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.NegativeSignal, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPINegativeSignal(d))
	}
	return out, total, nil
}

// ListAllNegativeSignals returns all active negative signals for a viewer to apply during ranking.
func (s *DiscoveryStore) ListAllNegativeSignals(ctx context.Context, accountID string) ([]api.NegativeSignal, error) {
	if accountID == "" {
		return nil, nil
	}
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	var docs []negativeSignalDoc
	if err := ds.Collection(negativeSignalsCollection).Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt")},
			Limit: 1000,
		},
		&docs,
	); err != nil {
		return nil, err
	}
	out := make([]api.NegativeSignal, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPINegativeSignal(d))
	}
	return out, nil
}

// DeleteNegativeSignal removes one negative feedback entry owned by accountID.
func (s *DiscoveryStore) DeleteNegativeSignal(ctx context.Context, accountID, feedbackID string) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	deleted, err := ds.Collection(negativeSignalsCollection).DeleteOne(ctx, datastore.And(
		datastore.Eq("accountId", accountID),
		datastore.Eq("feedbackId", feedbackID),
	))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrFeedbackNotFound
	}
	return nil
}

// ReplaceBoardRankings atomically swaps all rows for one (board, partition) leaderboard.
func (s *DiscoveryStore) ReplaceBoardRankings(ctx context.Context, board, partition string, entries []api.RankingEntry) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(txCtx context.Context) error {
		col := ds.Collection(rankingsCollection)
		if _, err := col.DeleteMany(txCtx, datastore.And(
			datastore.Eq("board", board),
			datastore.Eq("partition", partition),
		)); err != nil {
			return err
		}
		if len(entries) == 0 {
			return nil
		}
		docs := make([]any, 0, len(entries))
		for _, e := range entries {
			docs = append(docs, rankingDoc{
				Board:     board,
				Partition: partition,
				Rank:      e.Rank,
				ItemKey:   e.ItemKey,
				Kind:      e.Kind,
				TargetID:  e.TargetID,
				Score:     e.Score,
				Item:      fromAPIItem(e.Item),
				UpdatedAt: e.UpdatedAt,
			})
		}
		return col.InsertMany(txCtx, docs, true)
	})
}

// ListRankings fetches a paginated leaderboard slice from discovery-rankings.
func (s *DiscoveryStore) ListRankings(ctx context.Context, q api.RankingQuery) ([]api.RankingEntry, int64, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, 0, err
	}
	col := ds.Collection(rankingsCollection)
	clauses := []datastore.Filter{
		datastore.Eq("board", q.Board),
		datastore.Eq("partition", q.Partition),
	}
	if q.YouthOnly {
		clauses = append(clauses, datastore.Eq("item.youthApproved", true), datastore.Eq("item.ageRating", "all"))
	}
	filter := datastore.And(clauses...)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	skip := int64(max(q.Page-1, 0)) * int64(q.PageSize)
	var docs []rankingDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Asc("rank")},
		Skip:  skip,
		Limit: int64(q.PageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.RankingEntry, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIRanking(d))
	}
	return out, total, nil
}

// GetLatestHourlySnapshots fetches the most recent snapshot per itemKey.
func (s *DiscoveryStore) GetLatestHourlySnapshots(ctx context.Context, itemKeys []string) (map[string]api.HourlySnapshot, error) {
	out := make(map[string]api.HourlySnapshot, len(itemKeys))
	if len(itemKeys) == 0 {
		return out, nil
	}
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	var docs []hourlySnapshotDoc
	if err := ds.Collection(hourlySnapshotsCollection).Find(
		ctx,
		datastore.In("itemKey", itemKeys),
		datastore.FindOptions{
			Sort: []datastore.SortField{datastore.Asc("itemKey"), datastore.Desc("hourBucket")},
		},
		&docs,
	); err != nil {
		return nil, err
	}
	for _, d := range docs {
		if _, seen := out[d.ItemKey]; !seen {
			out[d.ItemKey] = toAPIHourlySnapshot(d)
		}
	}
	return out, nil
}

// UpsertHourlySnapshots writes or replaces hourly velocity snapshots by (itemKey, hourBucket).
func (s *DiscoveryStore) UpsertHourlySnapshots(ctx context.Context, snapshots []api.HourlySnapshot) error {
	if len(snapshots) == 0 {
		return nil
	}
	ds, err := s.ds()
	if err != nil {
		return err
	}
	ops := make([]datastore.BulkOp, 0, len(snapshots))
	for _, snap := range snapshots {
		doc := hourlySnapshotDoc{
			ItemKey:        snap.ItemKey,
			Kind:           snap.Kind,
			TargetID:       snap.TargetID,
			Partition:      snap.Partition,
			HourBucket:     snap.HourBucket,
			Views:          snap.Views,
			Likes:          snap.Likes,
			Coins:          snap.Coins,
			Favorites:      snap.Favorites,
			Comments:       snap.Comments,
			Reposts:        snap.Reposts,
			DeltaViews:     snap.DeltaViews,
			DeltaLikes:     snap.DeltaLikes,
			DeltaCoins:     snap.DeltaCoins,
			DeltaFavorites: snap.DeltaFavorites,
			DeltaComments:  snap.DeltaComments,
			DeltaReposts:   snap.DeltaReposts,
			VelocityScore:  snap.VelocityScore,
			UpdatedAt:      snap.UpdatedAt,
		}
		ops = append(ops, datastore.BulkOp{
			Kind: datastore.BulkReplaceOne,
			Filter: datastore.And(
				datastore.Eq("itemKey", doc.ItemKey),
				datastore.Eq("hourBucket", doc.HourBucket),
			),
			Doc:    doc,
			Upsert: true,
		})
	}
	_, err = ds.Collection(hourlySnapshotsCollection).BulkWrite(ctx, ops, false)
	return err
}

// ListSurgingSnapshots returns the highest-velocity hourly snapshots for the latest bucket.
func (s *DiscoveryStore) ListSurgingSnapshots(ctx context.Context, kind, partition string, hourBucket int64, limit int) ([]api.HourlySnapshot, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	clauses := []datastore.Filter{datastore.Gt("velocityScore", float64(0))}
	if kind != "" {
		clauses = append(clauses, datastore.Eq("kind", kind))
	}
	if partition != "" {
		clauses = append(clauses, datastore.Eq("partition", partition))
	}
	if hourBucket > 0 {
		clauses = append(clauses, datastore.Gte("hourBucket", hourBucket))
	}
	var docs []hourlySnapshotDoc
	if err := ds.Collection(hourlySnapshotsCollection).Find(ctx, datastore.And(clauses...), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("hourBucket"), datastore.Desc("velocityScore")},
		Limit: int64(limit * 2),
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.HourlySnapshot, 0, min(len(docs), limit))
	seen := make(map[string]bool, len(docs))
	for _, d := range docs {
		if seen[d.ItemKey] {
			continue
		}
		seen[d.ItemKey] = true
		out = append(out, toAPIHourlySnapshot(d))
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

// CreateWeeklyPick inserts a new editorial Weekly Picks issue.
func (s *DiscoveryStore) CreateWeeklyPick(ctx context.Context, issue api.WeeklyPickIssue) (api.WeeklyPickIssue, error) {
	ds, err := s.ds()
	if err != nil {
		return api.WeeklyPickIssue{}, err
	}
	now := s.nowMillis(issue.CreatedAt)
	issue.CreatedAt = now
	issue.UpdatedAt = now
	if issue.Status == "" {
		issue.Status = api.WeeklyPickPublished
	}
	if issue.Status == api.WeeklyPickPublished && issue.PublishedAt == 0 {
		issue.PublishedAt = now
	}
	doc := weeklyPickDoc{
		IssueNumber: issue.IssueNumber,
		Title:       issue.Title,
		Subtitle:    issue.Subtitle,
		CoverURL:    issue.CoverURL,
		Status:      issue.Status,
		PublishedAt: issue.PublishedAt,
		EditorID:    issue.EditorID,
		Items:       fromAPIWeeklyPickItems(issue.Items),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := ds.Collection(weeklyPicksCollection).InsertOne(ctx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.WeeklyPickIssue{}, api.ErrWeeklyPickExists
		}
		return api.WeeklyPickIssue{}, err
	}
	return toAPIWeeklyPick(doc), nil
}

// GetWeeklyPick fetches one Weekly Picks issue by issueNumber.
func (s *DiscoveryStore) GetWeeklyPick(ctx context.Context, issueNumber int, includeDraft bool) (api.WeeklyPickIssue, error) {
	ds, err := s.ds()
	if err != nil {
		return api.WeeklyPickIssue{}, err
	}
	clauses := []datastore.Filter{datastore.Eq("issueNumber", issueNumber)}
	if !includeDraft {
		clauses = append(clauses, datastore.Eq("status", api.WeeklyPickPublished))
	}
	var doc weeklyPickDoc
	err = ds.Collection(weeklyPicksCollection).FindOne(ctx, datastore.And(clauses...), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.WeeklyPickIssue{}, api.ErrWeeklyPickNotFound
	}
	if err != nil {
		return api.WeeklyPickIssue{}, err
	}
	return toAPIWeeklyPick(doc), nil
}

// ListWeeklyPicks returns paginated Weekly Picks issues ordered newest issueNumber first.
func (s *DiscoveryStore) ListWeeklyPicks(ctx context.Context, includeDraft bool, page, pageSize int) ([]api.WeeklyPickIssue, int64, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, 0, err
	}
	col := ds.Collection(weeklyPicksCollection)
	filter := datastore.All()
	if !includeDraft {
		filter = datastore.Eq("status", api.WeeklyPickPublished)
	}
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	skip := int64(max(page-1, 0)) * int64(pageSize)
	var docs []weeklyPickDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("issueNumber")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.WeeklyPickIssue, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIWeeklyPick(d))
	}
	return out, total, nil
}

// UpdateWeeklyPick applies mutable updates to an editorial Weekly Picks issue.
func (s *DiscoveryStore) UpdateWeeklyPick(ctx context.Context, issueNumber int, patch api.WeeklyPickPatch) (api.WeeklyPickIssue, error) {
	ds, err := s.ds()
	if err != nil {
		return api.WeeklyPickIssue{}, err
	}
	now := s.nowMillis(patch.UpdatedAt)
	mut := datastore.NewMutation().Set("updatedAt", now)
	if patch.EditorID != "" {
		mut = mut.Set("editorId", patch.EditorID)
	}
	if patch.Title != nil {
		mut = mut.Set("title", *patch.Title)
	}
	if patch.Subtitle != nil {
		mut = mut.Set("subtitle", *patch.Subtitle)
	}
	if patch.CoverURL != nil {
		mut = mut.Set("coverUrl", *patch.CoverURL)
	}
	if patch.Status != nil {
		mut = mut.Set("status", *patch.Status)
		if *patch.Status == api.WeeklyPickPublished && patch.PublishedAt == nil {
			mut = mut.Set("publishedAt", now)
		}
	}
	if patch.PublishedAt != nil {
		mut = mut.Set("publishedAt", *patch.PublishedAt)
	}
	if patch.ItemsSet {
		mut = mut.Set("items", fromAPIWeeklyPickItems(patch.Items))
	}
	var updated weeklyPickDoc
	err = ds.Collection(weeklyPicksCollection).FindOneAndUpdate(
		ctx,
		datastore.Eq("issueNumber", issueNumber),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.WeeklyPickIssue{}, api.ErrWeeklyPickNotFound
	}
	if err != nil {
		return api.WeeklyPickIssue{}, err
	}
	return toAPIWeeklyPick(updated), nil
}

// DeleteWeeklyPick deletes one editorial Weekly Picks issue.
func (s *DiscoveryStore) DeleteWeeklyPick(ctx context.Context, issueNumber int) error {
	ds, err := s.ds()
	if err != nil {
		return err
	}
	deleted, err := ds.Collection(weeklyPicksCollection).DeleteOne(ctx, datastore.Eq("issueNumber", issueNumber))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrWeeklyPickNotFound
	}
	return nil
}

// CreateGeoItem persists a geo-tagged item with auto-encoded GeoHash precisions 4, 5, 6, and 9.
func (s *DiscoveryStore) CreateGeoItem(ctx context.Context, item api.GeoItem) (api.GeoItem, error) {
	ds, err := s.ds()
	if err != nil {
		return api.GeoItem{}, err
	}
	now := s.nowMillis(item.CreatedAt)
	item.CreatedAt = now
	item.UpdatedAt = now
	if item.GeoItemID == "" {
		id, err := s.newUUID(now)
		if err != nil {
			return api.GeoItem{}, err
		}
		item.GeoItemID = id
	}
	if item.AgeRating == "" {
		item.AgeRating = "all"
	}
	item.GeoHash4, item.GeoHash5, item.GeoHash6, item.GeoHash9 = ranking.EncodeGeoHashes(item.Lat, item.Lng)
	doc := geoItemDoc{
		GeoItemID:       item.GeoItemID,
		Kind:            item.Kind,
		TargetID:        item.TargetID,
		Title:           item.Title,
		Summary:         item.Summary,
		CoverURL:        item.CoverURL,
		AuthorAccountID: item.AuthorAccountID,
		AuthorUID:       item.AuthorUID,
		CityCode:        item.CityCode,
		PlaceName:       item.PlaceName,
		Lat:             item.Lat,
		Lng:             item.Lng,
		GeoHash4:        item.GeoHash4,
		GeoHash5:        item.GeoHash5,
		GeoHash6:        item.GeoHash6,
		GeoHash9:        item.GeoHash9,
		Tags:            slices.Clone(item.Tags),
		Topics:          slices.Clone(item.Topics),
		AgeRating:       item.AgeRating,
		YouthApproved:   item.YouthApproved,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := ds.Collection(geoItemsCollection).InsertOne(ctx, doc); err != nil {
		return api.GeoItem{}, err
	}
	return item, nil
}

// QueryNearbyGeoItems queries discovery-geo-items across center + 8 neighbor GeoHash cells or by cityCode.
func (s *DiscoveryStore) QueryNearbyGeoItems(ctx context.Context, q api.NearbyQuery) ([]api.GeoItem, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	var clauses []datastore.Filter
	if len(q.Cells) > 0 {
		switch q.Precision {
		case 4:
			clauses = append(clauses, datastore.In("geohash4", q.Cells))
		case 5:
			clauses = append(clauses, datastore.In("geohash5", q.Cells))
		case 6:
			clauses = append(clauses, datastore.In("geohash6", q.Cells))
		case 9:
			clauses = append(clauses, datastore.In("geohash9", q.Cells))
		default:
			// Precision 7 or 8 queries prefix against geohash9 over the 9 cells.
			orClauses := make([]datastore.Filter, 0, len(q.Cells))
			for _, cell := range q.Cells {
				orClauses = append(orClauses, datastore.Prefix("geohash9", cell, false))
			}
			clauses = append(clauses, datastore.Or(orClauses...))
		}
	} else if q.CityCode != "" {
		clauses = append(clauses, datastore.Eq("cityCode", q.CityCode))
	}
	if q.Kind != "" {
		clauses = append(clauses, datastore.Eq("kind", q.Kind))
	}
	if q.YouthOnly {
		clauses = append(clauses, datastore.Eq("youthApproved", true), datastore.Eq("ageRating", "all"))
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 300
	}
	var docs []geoItemDoc
	if err := ds.Collection(geoItemsCollection).Find(
		ctx,
		datastore.And(clauses...),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt")},
			Limit: int64(limit),
		},
		&docs,
	); err != nil {
		return nil, err
	}
	out := make([]api.GeoItem, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIGeoItem(d))
	}
	return out, nil
}

// ExportAccountData exports all user-owned interactions, exposures, negative feedback, and geo check-ins.
func (s *DiscoveryStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	ds, err := s.ds()
	if err != nil {
		return api.ExportBundle{}, err
	}
	var bundle api.ExportBundle

	interactions, err := s.ListUserInteractions(ctx, accountID, 5000)
	if err != nil {
		return bundle, err
	}
	bundle.Interactions = interactions

	var expDocs []exposureDoc
	if err := ds.Collection(exposuresCollection).Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{Limit: 5000}, &expDocs); err != nil {
		return bundle, err
	}
	for _, d := range expDocs {
		bundle.Exposures = append(bundle.Exposures, toAPIExposure(d))
	}

	negatives, err := s.ListAllNegativeSignals(ctx, accountID)
	if err != nil {
		return bundle, err
	}
	bundle.NegativeSignals = negatives

	var geoDocs []geoItemDoc
	if err := ds.Collection(geoItemsCollection).Find(ctx, datastore.Eq("authorAccountId", accountID), datastore.FindOptions{Limit: 5000}, &geoDocs); err != nil {
		return bundle, err
	}
	for _, d := range geoDocs {
		bundle.GeoItems = append(bundle.GeoItems, toAPIGeoItem(d))
	}
	return bundle, nil
}

// CleanupAccountData deletes user-private discovery signals/exposures/check-ins and archives authored catalog rows.
func (s *DiscoveryStore) CleanupAccountData(ctx context.Context, accountID string) error {
	if accountID == "" {
		return nil
	}
	ds, err := s.ds()
	if err != nil {
		return err
	}
	if _, err := ds.Collection(interactionsCollection).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	if _, err := ds.Collection(exposuresCollection).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	if _, err := ds.Collection(negativeSignalsCollection).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	if _, err := ds.Collection(geoItemsCollection).DeleteMany(ctx, datastore.Eq("authorAccountId", accountID)); err != nil {
		return err
	}
	_, err = ds.Collection(itemsCollection).UpdateMany(
		ctx,
		datastore.Eq("authorAccountId", accountID),
		datastore.NewMutation().Set("status", api.ItemStatusArchived).Set("updatedAt", s.nowMillis(0)),
	)
	return err
}
