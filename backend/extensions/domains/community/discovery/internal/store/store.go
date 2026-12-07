package store

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/ranking"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// DiscoveryStore implements api.Store, api.Partitions, and api.Catalog over the
// nine MongoDB collections exclusively owned by domains.discovery.
type DiscoveryStore struct {
	DB     docconn.Connection
	Tx     transaction.Transactor
	Clock  clock.Source
	Random io.Reader
}

func (s *DiscoveryStore) database() (*mongo.Database, error) {
	if s == nil || s.DB == nil {
		return nil, errors.New("discovery database unavailable")
	}
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("discovery database unavailable")
	}
	return db, nil
}

func (s *DiscoveryStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Tx != nil {
		return s.Tx.Within(ctx, fn)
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

func (s *DiscoveryStore) ensureSeededPartitions(ctx context.Context, db *mongo.Database) error {
	col := db.Collection(partitionsCollection)
	count, err := col.EstimatedDocumentCount(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	now := s.nowMillis(0)
	seeds := DefaultSeedPartitions(now)
	models := make([]mongo.WriteModel, 0, len(seeds))
	for _, p := range seeds {
		doc := fromAPIPartition(p)
		models = append(models, mongo.NewUpdateOneModel().
			SetFilter(bson.M{"slug": doc.Slug}).
			SetUpdate(bson.M{"$setOnInsert": doc}).
			SetUpsert(true))
	}
	_, err = col.BulkWrite(ctx, models, options.BulkWrite().SetOrdered(false))
	return err
}

// ValidatePartition implements api.Partitions (discovery.partitions@1).
func (s *DiscoveryStore) ValidatePartition(ctx context.Context, partitionSlug, subPartitionSlug string) (bool, error) {
	pSlug := strings.TrimSpace(partitionSlug)
	spSlug := strings.TrimSpace(subPartitionSlug)
	if pSlug == "" {
		return spSlug == "", nil
	}
	db, err := s.database()
	if err != nil {
		return false, err
	}
	if err := s.ensureSeededPartitions(ctx, db); err != nil {
		return false, err
	}
	var parent partitionDoc
	err = db.Collection(partitionsCollection).FindOne(ctx, bson.M{"slug": pSlug, "level": 1, "visible": true}).Decode(&parent)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if spSlug == "" {
		return true, nil
	}
	var child partitionDoc
	err = db.Collection(partitionsCollection).FindOne(ctx, bson.M{
		"slug":       spSlug,
		"parentSlug": pSlug,
		"level":      2,
		"visible":    true,
	}).Decode(&child)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	if err := s.ensureSeededPartitions(ctx, db); err != nil {
		return nil, err
	}
	filter := bson.M{}
	if !includeHidden {
		filter["visible"] = true
	}
	cur, err := db.Collection(partitionsCollection).Find(ctx, filter, options.Find().SetSort(bson.D{
		{Key: "level", Value: 1},
		{Key: "sortOrder", Value: 1},
		{Key: "slug", Value: 1},
	}))
	if err != nil {
		return nil, err
	}
	defer func() {
		// Read-only partition cursor already decoded; closing error does not affect returned slice.
		_ = cur.Close(ctx)
	}()
	var docs []partitionDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	db, err := s.database()
	if err != nil {
		return api.Partition{}, err
	}
	if err := s.ensureSeededPartitions(ctx, db); err != nil {
		return api.Partition{}, err
	}
	var doc partitionDoc
	err = db.Collection(partitionsCollection).FindOne(ctx, bson.M{"slug": strings.TrimSpace(slug)}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Partition{}, api.ErrPartitionNotFound
	}
	if err != nil {
		return api.Partition{}, err
	}
	return toAPIPartition(doc), nil
}

// CreatePartition inserts a new level-1 or level-2 partition, enforcing parent validity and slug uniqueness.
func (s *DiscoveryStore) CreatePartition(ctx context.Context, p api.Partition) (api.Partition, error) {
	db, err := s.database()
	if err != nil {
		return api.Partition{}, err
	}
	if err := s.ensureSeededPartitions(ctx, db); err != nil {
		return api.Partition{}, err
	}
	now := s.nowMillis(p.CreatedAt)
	p.CreatedAt = now
	p.UpdatedAt = now
	if p.AgeRating == "" {
		p.AgeRating = "all"
	}
	col := db.Collection(partitionsCollection)
	if p.Level == 2 {
		var parent partitionDoc
		err := col.FindOne(ctx, bson.M{"slug": p.ParentSlug, "level": 1}).Decode(&parent)
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.Partition{}, api.ErrParentPartitionBad
		}
		if err != nil {
			return api.Partition{}, err
		}
	} else {
		p.Level = 1
		p.ParentSlug = ""
	}
	_, err = col.InsertOne(ctx, fromAPIPartition(p))
	if mongo.IsDuplicateKeyError(err) {
		return api.Partition{}, api.ErrPartitionSlugTaken
	}
	if err != nil {
		return api.Partition{}, err
	}
	return p, nil
}

// UpdatePartition updates mutable metadata fields on an existing partition.
func (s *DiscoveryStore) UpdatePartition(ctx context.Context, slug string, patch api.PartitionPatch) (api.Partition, error) {
	db, err := s.database()
	if err != nil {
		return api.Partition{}, err
	}
	col := db.Collection(partitionsCollection)
	var existing partitionDoc
	err = col.FindOne(ctx, bson.M{"slug": slug}).Decode(&existing)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Partition{}, api.ErrPartitionNotFound
	}
	if err != nil {
		return api.Partition{}, err
	}

	set := bson.M{"updatedAt": s.nowMillis(patch.UpdatedAt)}
	if patch.ParentSlug != nil {
		newParent := strings.TrimSpace(*patch.ParentSlug)
		if newParent == "" {
			set["parentSlug"] = ""
			set["level"] = 1
		} else {
			if newParent == slug {
				return api.Partition{}, api.ErrParentPartitionBad
			}
			var parent partitionDoc
			if pErr := col.FindOne(ctx, bson.M{"slug": newParent, "level": 1}).Decode(&parent); errors.Is(pErr, mongo.ErrNoDocuments) {
				return api.Partition{}, api.ErrParentPartitionBad
			} else if pErr != nil {
				return api.Partition{}, pErr
			}
			set["parentSlug"] = newParent
			set["level"] = 2
		}
	}
	if patch.Titles != nil {
		set["titles"] = patch.Titles
	}
	if patch.Description != nil {
		set["description"] = *patch.Description
	}
	if patch.Icon != nil {
		set["icon"] = *patch.Icon
	}
	if patch.SortOrder != nil {
		set["sortOrder"] = *patch.SortOrder
	}
	if patch.Visible != nil {
		set["visible"] = *patch.Visible
	}
	if patch.AgeRating != nil {
		set["ageRating"] = *patch.AgeRating
	}

	var updated partitionDoc
	err = col.FindOneAndUpdate(
		ctx,
		bson.M{"slug": slug},
		bson.M{"$set": set},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Partition{}, api.ErrPartitionNotFound
	}
	if err != nil {
		return api.Partition{}, err
	}
	return toAPIPartition(updated), nil
}

// DeletePartition deletes a partition after ensuring no child sub-partitions reference it.
func (s *DiscoveryStore) DeletePartition(ctx context.Context, slug string) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	col := db.Collection(partitionsCollection)
	children, err := col.CountDocuments(ctx, bson.M{"parentSlug": slug})
	if err != nil {
		return err
	}
	if children > 0 {
		return api.ErrPartitionHasChildren
	}
	res, err := col.DeleteOne(ctx, bson.M{"slug": slug})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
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
	db, err := s.database()
	if err != nil {
		return err
	}
	_, err = db.Collection(itemsCollection).DeleteOne(ctx, bson.M{
		"itemKey": api.MakeItemKey(kind, targetID),
	})
	return err
}

// UpsertItem upserts a normalized work into discovery-items and refreshes its baseline hotScore.
func (s *DiscoveryStore) UpsertItem(ctx context.Context, item api.DiscoveryItem) (api.DiscoveryItem, error) {
	db, err := s.database()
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
	_, err = db.Collection(itemsCollection).ReplaceOne(
		ctx,
		bson.M{"itemKey": doc.ItemKey},
		doc,
		options.Replace().SetUpsert(true),
	)
	if err != nil {
		return api.DiscoveryItem{}, err
	}
	return item, nil
}

// GetItem looks up a discovery item by exact kind and targetId.
func (s *DiscoveryStore) GetItem(ctx context.Context, kind, targetID string) (api.DiscoveryItem, error) {
	db, err := s.database()
	if err != nil {
		return api.DiscoveryItem{}, err
	}
	var doc itemDoc
	err = db.Collection(itemsCollection).FindOne(ctx, bson.M{"itemKey": api.MakeItemKey(kind, targetID)}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.DiscoveryItem{}, api.ErrItemNotFound
	}
	if err != nil {
		return api.DiscoveryItem{}, err
	}
	return toAPIItem(doc), nil
}

// GetItemByRef looks up a discovery item by kind and either targetId or shortCode.
func (s *DiscoveryStore) GetItemByRef(ctx context.Context, kind, ref string) (api.DiscoveryItem, error) {
	db, err := s.database()
	if err != nil {
		return api.DiscoveryItem{}, err
	}
	cleanRef := strings.TrimSpace(ref)
	var doc itemDoc
	err = db.Collection(itemsCollection).FindOne(ctx, bson.M{
		"kind": kind,
		"$or": []bson.M{
			{"targetId": cleanRef},
			{"shortCode": cleanRef},
		},
	}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	cur, err := db.Collection(itemsCollection).Find(ctx, bson.M{"itemKey": bson.M{"$in": itemKeys}})
	if err != nil {
		return nil, err
	}
	defer func() {
		// Read-only batch cursor decoded completely; closing failure cannot affect returned map.
		_ = cur.Close(ctx)
	}()
	var docs []itemDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	for _, d := range docs {
		out[d.ItemKey] = toAPIItem(d)
	}
	return out, nil
}

// ListCandidateItems lists active discovery items matching the requested query bounds.
func (s *DiscoveryStore) ListCandidateItems(ctx context.Context, q api.ItemQuery) ([]api.DiscoveryItem, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	filter := bson.M{"status": api.ItemStatusActive}
	if q.Kind != "" {
		filter["kind"] = q.Kind
	}
	if q.Partition != "" {
		filter["$or"] = []bson.M{
			{"partition": q.Partition},
			{"subPartition": q.Partition},
		}
	}
	if q.SubPartition != "" {
		filter["subPartition"] = q.SubPartition
	}
	if q.MaxFollowers != nil {
		filter["authorFollowers"] = bson.M{"$lte": *q.MaxFollowers}
	}
	if q.MinPublished > 0 {
		filter["publishedAt"] = bson.M{"$gte": q.MinPublished}
	}
	if q.YouthOnly {
		filter["youthApproved"] = true
		filter["ageRating"] = "all"
	}
	if len(q.ExcludeKeys) > 0 {
		filter["itemKey"] = bson.M{"$nin": q.ExcludeKeys}
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 200
	}
	sortSpec := bson.D{{Key: "publishedAt", Value: -1}, {Key: "itemKey", Value: 1}}
	if q.SortByHot {
		sortSpec = bson.D{{Key: "hotScore", Value: -1}, {Key: "publishedAt", Value: -1}}
	}
	cur, err := db.Collection(itemsCollection).Find(ctx, filter, options.Find().SetSort(sortSpec).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	defer func() {
		// Read-only candidate cursor decoded completely; closing failure does not alter results.
		_ = cur.Close(ctx)
	}()
	var docs []itemDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.DiscoveryItem, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIItem(d))
	}
	return out, nil
}

// RecordSignal persists an interaction, updates item engagement counters, and increments the hourly snapshot delta.
func (s *DiscoveryStore) RecordSignal(ctx context.Context, inter api.Interaction) error {
	db, err := s.database()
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
	if err := db.Collection(itemsCollection).FindOne(ctx, bson.M{"itemKey": inter.ItemKey}).Decode(&item); err == nil {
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
	if _, err := db.Collection(interactionsCollection).InsertOne(ctx, doc); err != nil {
		return err
	}

	// Update candidate counter and hourly velocity snapshot delta for engagement signals.
	incItem := bson.M{}
	incSnap := bson.M{}
	defCfg := config.Defaults()
	var velDelta float64
	switch inter.Signal {
	case api.SignalClick:
		incItem["views"] = int64(1)
		incSnap["views"] = int64(1)
		incSnap["deltaViews"] = int64(1)
		velDelta = defCfg.ViewWeight
	case api.SignalLike:
		incItem["likes"] = int64(1)
		incSnap["likes"] = int64(1)
		incSnap["deltaLikes"] = int64(1)
		velDelta = defCfg.LikeWeight
	case api.SignalCoin:
		incItem["coins"] = int64(1)
		incSnap["coins"] = int64(1)
		incSnap["deltaCoins"] = int64(1)
		velDelta = defCfg.CoinWeight
	case api.SignalFavorite:
		incItem["favorites"] = int64(1)
		incSnap["favorites"] = int64(1)
		incSnap["deltaFavorites"] = int64(1)
		velDelta = defCfg.FavoriteWeight
	}
	if len(incItem) > 0 && itemFound {
		if _, err := db.Collection(itemsCollection).UpdateOne(
			ctx,
			bson.M{"itemKey": inter.ItemKey},
			bson.M{"$inc": incItem, "$set": bson.M{"updatedAt": now}},
		); err != nil {
			return err
		}
	}
	if velDelta > 0 {
		hourBucket := ranking.TruncateHourUTC(now)
		incSnap["velocityScore"] = velDelta
		_, err := db.Collection(hourlySnapshotsCollection).UpdateOne(
			ctx,
			bson.M{"itemKey": inter.ItemKey, "hourBucket": hourBucket},
			bson.M{
				"$inc": incSnap,
				"$set": bson.M{
					"kind":      inter.Kind,
					"targetId":  inter.TargetID,
					"partition": inter.Partition,
					"updatedAt": now,
				},
			},
			options.UpdateOne().SetUpsert(true),
		)
		if err != nil {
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
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 100
	}
	cur, err := db.Collection(interactionsCollection).Find(
		ctx,
		bson.M{"accountId": accountID},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Read-only interaction cursor fully decoded; closing error cannot alter returned data.
		_ = cur.Close(ctx)
	}()
	var docs []interactionDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 500
	}
	col := db.Collection(interactionsCollection)
	seedFilter := bson.M{"itemKey": bson.M{"$in": itemKeys}}
	if excludeAccountID != "" {
		seedFilter["accountId"] = bson.M{"$ne": excludeAccountID}
	}
	cur, err := col.Find(ctx, seedFilter, options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(200))
	if err != nil {
		return nil, err
	}
	var seedDocs []interactionDoc
	err = cur.All(ctx, &seedDocs)
	// Read-only seed interaction cursor already consumed; close failure does not affect peer discovery.
	_ = cur.Close(ctx)
	if err != nil {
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

	peerCur, err := col.Find(
		ctx,
		bson.M{"accountId": bson.M{"$in": peers}},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Read-only peer interaction cursor fully decoded; close error does not affect returned slice.
		_ = peerCur.Close(ctx)
	}()
	var peerDocs []interactionDoc
	if err := peerCur.All(ctx, &peerDocs); err != nil {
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
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	cur, err := db.Collection(exposuresCollection).Find(
		ctx,
		bson.M{"accountId": accountID, "servedAt": bson.M{"$gte": sinceMillis}},
		options.Find().SetProjection(bson.M{"itemKey": 1}).SetLimit(2000),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Read-only exposure cursor decoded completely; close error does not alter returned keys.
		_ = cur.Close(ctx)
	}()
	var docs []exposureDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	db, err := s.database()
	if err != nil {
		return err
	}
	models := make([]mongo.WriteModel, 0, len(exposures))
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
		models = append(models, mongo.NewReplaceOneModel().
			SetFilter(bson.M{"accountId": doc.AccountID, "itemKey": doc.ItemKey}).
			SetReplacement(doc).
			SetUpsert(true))
	}
	if len(models) == 0 {
		return nil
	}
	_, err = db.Collection(exposuresCollection).BulkWrite(ctx, models, options.BulkWrite().SetOrdered(false))
	return err
}

// CreateNegativeSignal writes a real-time negative feedback signal to user-negative-signals.
func (s *DiscoveryStore) CreateNegativeSignal(ctx context.Context, sig api.NegativeSignal) (api.NegativeSignal, error) {
	db, err := s.database()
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
	if _, err := db.Collection(negativeSignalsCollection).InsertOne(ctx, doc); err != nil {
		return api.NegativeSignal{}, err
	}
	return sig, nil
}

// ListNegativeSignals returns paginated negative feedback rules owned by accountID.
func (s *DiscoveryStore) ListNegativeSignals(ctx context.Context, accountID string, page, pageSize int) ([]api.NegativeSignal, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	col := db.Collection(negativeSignalsCollection)
	filter := bson.M{"accountId": accountID}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	skip := int64(max(page-1, 0)) * int64(pageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Read-only negative-signal cursor fully decoded; closing error does not affect result.
		_ = cur.Close(ctx)
	}()
	var docs []negativeSignalDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	cur, err := db.Collection(negativeSignalsCollection).Find(
		ctx,
		bson.M{"accountId": accountID},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(1000),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Read-only negative-signal cursor decoded completely; closing failure does not alter filter state.
		_ = cur.Close(ctx)
	}()
	var docs []negativeSignalDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	db, err := s.database()
	if err != nil {
		return err
	}
	res, err := db.Collection(negativeSignalsCollection).DeleteOne(ctx, bson.M{
		"accountId":  accountID,
		"feedbackId": feedbackID,
	})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return api.ErrFeedbackNotFound
	}
	return nil
}

// ReplaceBoardRankings atomically swaps all rows for one (board, partition) leaderboard.
func (s *DiscoveryStore) ReplaceBoardRankings(ctx context.Context, board, partition string, entries []api.RankingEntry) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(txCtx context.Context) error {
		col := db.Collection(rankingsCollection)
		if _, err := col.DeleteMany(txCtx, bson.M{"board": board, "partition": partition}); err != nil {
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
		_, err := col.InsertMany(txCtx, docs)
		return err
	})
}

// ListRankings fetches a paginated leaderboard slice from discovery-rankings.
func (s *DiscoveryStore) ListRankings(ctx context.Context, q api.RankingQuery) ([]api.RankingEntry, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	col := db.Collection(rankingsCollection)
	filter := bson.M{
		"board":     q.Board,
		"partition": q.Partition,
	}
	if q.YouthOnly {
		filter["item.youthApproved"] = true
		filter["item.ageRating"] = "all"
	}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	skip := int64(max(q.Page-1, 0)) * int64(q.PageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "rank", Value: 1}}).
		SetSkip(skip).
		SetLimit(int64(q.PageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Read-only ranking cursor fully decoded; closing error cannot affect returned page.
		_ = cur.Close(ctx)
	}()
	var docs []rankingDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	cur, err := db.Collection(hourlySnapshotsCollection).Find(
		ctx,
		bson.M{"itemKey": bson.M{"$in": itemKeys}},
		options.Find().SetSort(bson.D{{Key: "itemKey", Value: 1}, {Key: "hourBucket", Value: -1}}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Read-only hourly snapshot cursor fully decoded; close error does not alter returned map.
		_ = cur.Close(ctx)
	}()
	var docs []hourlySnapshotDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	db, err := s.database()
	if err != nil {
		return err
	}
	models := make([]mongo.WriteModel, 0, len(snapshots))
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
		models = append(models, mongo.NewReplaceOneModel().
			SetFilter(bson.M{"itemKey": doc.ItemKey, "hourBucket": doc.HourBucket}).
			SetReplacement(doc).
			SetUpsert(true))
	}
	_, err = db.Collection(hourlySnapshotsCollection).BulkWrite(ctx, models, options.BulkWrite().SetOrdered(false))
	return err
}

// ListSurgingSnapshots returns the highest-velocity hourly snapshots for the latest bucket.
func (s *DiscoveryStore) ListSurgingSnapshots(ctx context.Context, kind, partition string, hourBucket int64, limit int) ([]api.HourlySnapshot, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	col := db.Collection(hourlySnapshotsCollection)
	filter := bson.M{"velocityScore": bson.M{"$gt": 0}}
	if kind != "" {
		filter["kind"] = kind
	}
	if partition != "" {
		filter["partition"] = partition
	}
	if hourBucket > 0 {
		filter["hourBucket"] = bson.M{"$gte": hourBucket}
	}
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "hourBucket", Value: -1}, {Key: "velocityScore", Value: -1}}).
		SetLimit(int64(limit*2)))
	if err != nil {
		return nil, err
	}
	defer func() {
		// Read-only surging cursor fully decoded; close error does not alter returned snapshots.
		_ = cur.Close(ctx)
	}()
	var docs []hourlySnapshotDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	db, err := s.database()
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
	if _, err := db.Collection(weeklyPicksCollection).InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return api.WeeklyPickIssue{}, api.ErrWeeklyPickExists
		}
		return api.WeeklyPickIssue{}, err
	}
	return toAPIWeeklyPick(doc), nil
}

// GetWeeklyPick fetches one Weekly Picks issue by issueNumber.
func (s *DiscoveryStore) GetWeeklyPick(ctx context.Context, issueNumber int, includeDraft bool) (api.WeeklyPickIssue, error) {
	db, err := s.database()
	if err != nil {
		return api.WeeklyPickIssue{}, err
	}
	filter := bson.M{"issueNumber": issueNumber}
	if !includeDraft {
		filter["status"] = api.WeeklyPickPublished
	}
	var doc weeklyPickDoc
	err = db.Collection(weeklyPicksCollection).FindOne(ctx, filter).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.WeeklyPickIssue{}, api.ErrWeeklyPickNotFound
	}
	if err != nil {
		return api.WeeklyPickIssue{}, err
	}
	return toAPIWeeklyPick(doc), nil
}

// ListWeeklyPicks returns paginated Weekly Picks issues ordered newest issueNumber first.
func (s *DiscoveryStore) ListWeeklyPicks(ctx context.Context, includeDraft bool, page, pageSize int) ([]api.WeeklyPickIssue, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	col := db.Collection(weeklyPicksCollection)
	filter := bson.M{}
	if !includeDraft {
		filter["status"] = api.WeeklyPickPublished
	}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	skip := int64(max(page-1, 0)) * int64(pageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "issueNumber", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		// Read-only weekly picks cursor fully decoded; closing failure cannot alter output.
		_ = cur.Close(ctx)
	}()
	var docs []weeklyPickDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	db, err := s.database()
	if err != nil {
		return api.WeeklyPickIssue{}, err
	}
	now := s.nowMillis(patch.UpdatedAt)
	set := bson.M{"updatedAt": now}
	if patch.EditorID != "" {
		set["editorId"] = patch.EditorID
	}
	if patch.Title != nil {
		set["title"] = *patch.Title
	}
	if patch.Subtitle != nil {
		set["subtitle"] = *patch.Subtitle
	}
	if patch.CoverURL != nil {
		set["coverUrl"] = *patch.CoverURL
	}
	if patch.Status != nil {
		set["status"] = *patch.Status
		if *patch.Status == api.WeeklyPickPublished && patch.PublishedAt == nil {
			set["publishedAt"] = now
		}
	}
	if patch.PublishedAt != nil {
		set["publishedAt"] = *patch.PublishedAt
	}
	if patch.ItemsSet {
		set["items"] = fromAPIWeeklyPickItems(patch.Items)
	}
	var updated weeklyPickDoc
	err = db.Collection(weeklyPicksCollection).FindOneAndUpdate(
		ctx,
		bson.M{"issueNumber": issueNumber},
		bson.M{"$set": set},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.WeeklyPickIssue{}, api.ErrWeeklyPickNotFound
	}
	if err != nil {
		return api.WeeklyPickIssue{}, err
	}
	return toAPIWeeklyPick(updated), nil
}

// DeleteWeeklyPick deletes one editorial Weekly Picks issue.
func (s *DiscoveryStore) DeleteWeeklyPick(ctx context.Context, issueNumber int) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	res, err := db.Collection(weeklyPicksCollection).DeleteOne(ctx, bson.M{"issueNumber": issueNumber})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return api.ErrWeeklyPickNotFound
	}
	return nil
}

// CreateGeoItem persists a geo-tagged item with auto-encoded GeoHash precisions 4, 5, 6, and 9.
func (s *DiscoveryStore) CreateGeoItem(ctx context.Context, item api.GeoItem) (api.GeoItem, error) {
	db, err := s.database()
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
	if _, err := db.Collection(geoItemsCollection).InsertOne(ctx, doc); err != nil {
		return api.GeoItem{}, err
	}
	return item, nil
}

// QueryNearbyGeoItems queries discovery-geo-items across center + 8 neighbor GeoHash cells or by cityCode.
func (s *DiscoveryStore) QueryNearbyGeoItems(ctx context.Context, q api.NearbyQuery) ([]api.GeoItem, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	filter := bson.M{}
	if len(q.Cells) > 0 {
		switch q.Precision {
		case 4:
			filter["geohash4"] = bson.M{"$in": q.Cells}
		case 5:
			filter["geohash5"] = bson.M{"$in": q.Cells}
		case 6:
			filter["geohash6"] = bson.M{"$in": q.Cells}
		case 9:
			filter["geohash9"] = bson.M{"$in": q.Cells}
		default:
			// Precision 7 or 8 queries prefix against geohash9 using regex anchors over the 9 cells.
			orClauses := make([]bson.M, 0, len(q.Cells))
			for _, cell := range q.Cells {
				orClauses = append(orClauses, bson.M{"geohash9": bson.M{"$regex": "^" + cell}})
			}
			filter["$or"] = orClauses
		}
	} else if q.CityCode != "" {
		filter["cityCode"] = q.CityCode
	}
	if q.Kind != "" {
		filter["kind"] = q.Kind
	}
	if q.YouthOnly {
		filter["youthApproved"] = true
		filter["ageRating"] = "all"
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 300
	}
	cur, err := db.Collection(geoItemsCollection).Find(
		ctx,
		filter,
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Read-only geo-item cursor decoded completely; closing failure does not alter results.
		_ = cur.Close(ctx)
	}()
	var docs []geoItemDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	db, err := s.database()
	if err != nil {
		return api.ExportBundle{}, err
	}
	var bundle api.ExportBundle

	interactions, err := s.ListUserInteractions(ctx, accountID, 5000)
	if err != nil {
		return bundle, err
	}
	bundle.Interactions = interactions

	expCur, err := db.Collection(exposuresCollection).Find(ctx, bson.M{"accountId": accountID}, options.Find().SetLimit(5000))
	if err != nil {
		return bundle, err
	}
	var expDocs []exposureDoc
	err = expCur.All(ctx, &expDocs)
	// Read-only exposure export cursor already consumed; close error cannot alter exported bundle.
	_ = expCur.Close(ctx)
	if err != nil {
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

	geoCur, err := db.Collection(geoItemsCollection).Find(ctx, bson.M{"authorAccountId": accountID}, options.Find().SetLimit(5000))
	if err != nil {
		return bundle, err
	}
	var geoDocs []geoItemDoc
	err = geoCur.All(ctx, &geoDocs)
	// Read-only geo export cursor already consumed; close error cannot alter exported bundle.
	_ = geoCur.Close(ctx)
	if err != nil {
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
	db, err := s.database()
	if err != nil {
		return err
	}
	if _, err := db.Collection(interactionsCollection).DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	if _, err := db.Collection(exposuresCollection).DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	if _, err := db.Collection(negativeSignalsCollection).DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	if _, err := db.Collection(geoItemsCollection).DeleteMany(ctx, bson.M{"authorAccountId": accountID}); err != nil {
		return err
	}
	_, err = db.Collection(itemsCollection).UpdateMany(
		ctx,
		bson.M{"authorAccountId": accountID},
		bson.M{"$set": bson.M{"status": api.ItemStatusArchived, "updatedAt": s.nowMillis(0)}},
	)
	return err
}
