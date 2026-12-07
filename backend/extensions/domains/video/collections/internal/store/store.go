package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/collections/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const (
	coverAssetPurpose = "collection-cover"
	coverAssetSlot    = "cover"
)

type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}

type episodeDoc struct {
	VideoUUID     string `bson:"videoUuid"`
	EpisodeNumber int    `bson:"episodeNumber"`
	SortOrder     int    `bson:"sortOrder"`
	CustomTitle   string `bson:"customTitle,omitempty"`
}

type seasonDoc struct {
	SeasonNumber int          `bson:"seasonNumber"`
	Title        string       `bson:"title"`
	Episodes     []episodeDoc `bson:"episodes"`
}

type collectionDoc struct {
	CollectionID    string      `bson:"collectionId"`
	OwnerAccountID  string      `bson:"ownerAccountId"`
	OwnerUID        int64       `bson:"ownerUid"`
	Kind            string      `bson:"kind"`
	Title           string      `bson:"title"`
	Description     string      `bson:"description,omitempty"`
	Cover           string      `bson:"cover,omitempty"`
	Visibility      string      `bson:"visibility"`
	Seasons         []seasonDoc `bson:"seasons"`
	SubscriberCount int64       `bson:"subscriberCount"`
	CreatedAt       int64       `bson:"createdAt"`
	UpdatedAt       int64       `bson:"updatedAt"`
}

type subscriptionDoc struct {
	CollectionID string `bson:"collectionId"`
	AccountID    string `bson:"accountId"`
	SubscribedAt int64  `bson:"subscribedAt"`
}

type CollectionStore struct {
	DB         docconn.Connection
	Tx         transaction.Transactor
	References AssetReferences
	Clock      clock.Source
}

func (s *CollectionStore) database() (*mongo.Database, error) {
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("collections database unavailable")
	}
	return db, nil
}

func (s *CollectionStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Tx != nil {
		return s.Tx.Within(ctx, fn)
	}
	return fn(ctx)
}

func toSeasonDocs(seasons []api.Season) []seasonDoc {
	out := make([]seasonDoc, 0, len(seasons))
	for _, s := range seasons {
		eps := make([]episodeDoc, 0, len(s.Episodes))
		for _, ep := range s.Episodes {
			eps = append(eps, episodeDoc{
				VideoUUID:     strings.ToLower(strings.TrimSpace(ep.VideoUUID)),
				EpisodeNumber: ep.EpisodeNumber,
				SortOrder:     ep.SortOrder,
				CustomTitle:   strings.TrimSpace(ep.CustomTitle),
			})
		}
		out = append(out, seasonDoc{
			SeasonNumber: s.SeasonNumber,
			Title:        strings.TrimSpace(s.Title),
			Episodes:     eps,
		})
	}
	return out
}

func toAPICollection(d collectionDoc) api.Collection {
	seasons := make([]api.Season, 0, len(d.Seasons))
	for _, s := range d.Seasons {
		eps := make([]api.Episode, 0, len(s.Episodes))
		for _, ep := range s.Episodes {
			eps = append(eps, api.Episode{
				VideoUUID:     ep.VideoUUID,
				EpisodeNumber: ep.EpisodeNumber,
				SortOrder:     ep.SortOrder,
				CustomTitle:   ep.CustomTitle,
			})
		}
		seasons = append(seasons, api.Season{
			SeasonNumber: s.SeasonNumber,
			Title:        s.Title,
			Episodes:     eps,
		})
	}
	vis := d.Visibility
	if vis == "" {
		vis = api.VisibilityPublic
	}
	kind := d.Kind
	if kind == "" {
		kind = api.KindCollection
	}
	return api.Collection{
		CollectionID:    d.CollectionID,
		OwnerAccountID:  d.OwnerAccountID,
		OwnerUID:        d.OwnerUID,
		Kind:            kind,
		Title:           d.Title,
		Description:     d.Description,
		Cover:           d.Cover,
		Visibility:      vis,
		Seasons:         seasons,
		SubscriberCount: d.SubscriberCount,
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}

func (s *CollectionStore) Create(ctx context.Context, in api.CreateInput) (api.Collection, error) {
	db, err := s.database()
	if err != nil {
		return api.Collection{}, err
	}
	now := in.Now
	if now <= 0 {
		now = clock.Now(s.Clock).UnixMilli()
	}
	colID, err := entropy.UUIDv7At(nil, time.UnixMilli(now))
	if err != nil {
		return api.Collection{}, err
	}
	doc := collectionDoc{
		CollectionID:    colID,
		OwnerAccountID:  in.OwnerAccountID,
		OwnerUID:        in.OwnerUID,
		Kind:            in.Kind,
		Title:           in.Title,
		Description:     in.Description,
		Cover:           in.Cover,
		Visibility:      in.Visibility,
		Seasons:         toSeasonDocs(in.Seasons),
		SubscriberCount: 0,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	err = s.withTx(ctx, func(tx context.Context) error {
		if _, err := db.Collection("video-collections").InsertOne(tx, doc); err != nil {
			return err
		}
		if s.References != nil && doc.Cover != "" {
			entity := "collection/" + colID
			if err := s.References.Attach(tx, in.OwnerAccountID, coverAssetPurpose, entity, coverAssetSlot, doc.Cover); err != nil {
				return err
			}
			if err := s.References.Mark(tx, entity, "approved"); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return api.Collection{}, err
	}
	return toAPICollection(doc), nil
}

func (s *CollectionStore) GetByID(ctx context.Context, collectionID string) (api.Collection, error) {
	db, err := s.database()
	if err != nil {
		return api.Collection{}, err
	}
	var doc collectionDoc
	err = db.Collection("video-collections", options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
		FindOne(ctx, bson.M{"collectionId": strings.ToLower(strings.TrimSpace(collectionID))}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Collection{}, api.ErrNotFound
	}
	if err != nil {
		return api.Collection{}, err
	}
	return toAPICollection(doc), nil
}

func (s *CollectionStore) Update(ctx context.Context, in api.UpdateInput) (api.Collection, error) {
	db, err := s.database()
	if err != nil {
		return api.Collection{}, err
	}
	lowerID := strings.ToLower(strings.TrimSpace(in.CollectionID))
	var updated collectionDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection("video-collections", options.Collection().SetReadPreference(readpref.Primary()))
		var cur collectionDoc
		if err := col.FindOne(tx, bson.M{"collectionId": lowerID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.OwnerAccountID != in.ActorAccountID {
			return api.ErrForbidden
		}
		set := bson.M{"updatedAt": in.Now}
		if in.Kind != nil {
			set["kind"] = *in.Kind
		}
		if in.Title != nil {
			set["title"] = *in.Title
		}
		if in.Description != nil {
			set["description"] = *in.Description
		}
		if in.Cover != nil {
			set["cover"] = *in.Cover
		}
		if in.Visibility != nil {
			set["visibility"] = *in.Visibility
		}
		if err := col.FindOneAndUpdate(
			tx,
			bson.M{"collectionId": lowerID},
			bson.M{"$set": set},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updated); err != nil {
			return err
		}
		if s.References != nil && in.Cover != nil {
			entity := "collection/" + lowerID
			if *in.Cover != "" {
				if err := s.References.Attach(tx, cur.OwnerAccountID, coverAssetPurpose, entity, coverAssetSlot, *in.Cover); err != nil {
					return err
				}
				if err := s.References.Mark(tx, entity, "approved"); err != nil {
					return err
				}
			} else if cur.Cover != "" {
				if err := s.References.Detach(tx, cur.OwnerAccountID, coverAssetPurpose, entity, coverAssetSlot); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return api.Collection{}, err
	}
	return toAPICollection(updated), nil
}

func (s *CollectionStore) Delete(ctx context.Context, collectionID, actorAccountID string, _ int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	lowerID := strings.ToLower(strings.TrimSpace(collectionID))
	return s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection("video-collections", options.Collection().SetReadPreference(readpref.Primary()))
		var cur collectionDoc
		if err := col.FindOne(tx, bson.M{"collectionId": lowerID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.OwnerAccountID != actorAccountID {
			return api.ErrForbidden
		}
		if _, err := col.DeleteOne(tx, bson.M{"collectionId": lowerID}); err != nil {
			return err
		}
		if _, err := db.Collection("video-collection-subscriptions").DeleteMany(tx, bson.M{"collectionId": lowerID}); err != nil {
			return err
		}
		if s.References != nil && cur.Cover != "" {
			_ = s.References.Mark(tx, "collection/"+lowerID, "archived") // Best-effort archival mark when deleting a collection.
		}
		return nil
	})
}

func (s *CollectionStore) ReplaceSeasons(ctx context.Context, collectionID, actorAccountID string, seasons []api.Season, now int64) (api.Collection, error) {
	db, err := s.database()
	if err != nil {
		return api.Collection{}, err
	}
	lowerID := strings.ToLower(strings.TrimSpace(collectionID))
	var updated collectionDoc
	err = s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection("video-collections", options.Collection().SetReadPreference(readpref.Primary()))
		var cur collectionDoc
		if err := col.FindOne(tx, bson.M{"collectionId": lowerID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.OwnerAccountID != actorAccountID {
			return api.ErrForbidden
		}
		return col.FindOneAndUpdate(
			tx,
			bson.M{"collectionId": lowerID},
			bson.M{"$set": bson.M{
				"seasons":   toSeasonDocs(seasons),
				"updatedAt": now,
			}},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updated)
	})
	if err != nil {
		return api.Collection{}, err
	}
	return toAPICollection(updated), nil
}

func (s *CollectionStore) Subscribe(ctx context.Context, collectionID, accountID string, now int64) (api.SubscriptionResult, error) {
	db, err := s.database()
	if err != nil {
		return api.SubscriptionResult{}, err
	}
	lowerID := strings.ToLower(strings.TrimSpace(collectionID))
	var result api.SubscriptionResult
	err = s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection("video-collections", options.Collection().SetReadPreference(readpref.Primary()))
		var cur collectionDoc
		if err := col.FindOne(tx, bson.M{"collectionId": lowerID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.Visibility == api.VisibilityPrivate && cur.OwnerAccountID != accountID {
			return api.ErrForbidden
		}
		subCol := db.Collection("video-collection-subscriptions", options.Collection().SetReadPreference(readpref.Primary()))
		upRes, upErr := subCol.UpdateOne(
			tx,
			bson.M{"collectionId": lowerID, "accountId": accountID},
			bson.M{"$setOnInsert": subscriptionDoc{
				CollectionID: lowerID,
				AccountID:    accountID,
				SubscribedAt: now,
			}},
			options.UpdateOne().SetUpsert(true),
		)
		if upErr != nil {
			return upErr
		}
		if upRes.UpsertedCount == 0 {
			result = api.SubscriptionResult{
				CollectionID:    lowerID,
				Subscribed:      true,
				SubscriberCount: cur.SubscriberCount,
			}
			return nil
		}
		var updated collectionDoc
		if err := col.FindOneAndUpdate(
			tx,
			bson.M{"collectionId": lowerID},
			bson.M{"$inc": bson.M{"subscriberCount": int64(1)}},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updated); err != nil {
			return err
		}
		result = api.SubscriptionResult{
			CollectionID:    lowerID,
			Subscribed:      true,
			SubscriberCount: updated.SubscriberCount,
		}
		return nil
	})
	return result, err
}

func (s *CollectionStore) Unsubscribe(ctx context.Context, collectionID, accountID string) (api.SubscriptionResult, error) {
	db, err := s.database()
	if err != nil {
		return api.SubscriptionResult{}, err
	}
	lowerID := strings.ToLower(strings.TrimSpace(collectionID))
	var result api.SubscriptionResult
	err = s.withTx(ctx, func(tx context.Context) error {
		col := db.Collection("video-collections", options.Collection().SetReadPreference(readpref.Primary()))
		var cur collectionDoc
		if err := col.FindOne(tx, bson.M{"collectionId": lowerID}).Decode(&cur); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.ErrNotFound
			}
			return err
		}
		subCol := db.Collection("video-collection-subscriptions", options.Collection().SetReadPreference(readpref.Primary()))
		delRes, err := subCol.DeleteOne(tx, bson.M{"collectionId": lowerID, "accountId": accountID})
		if err != nil {
			return err
		}
		if delRes.DeletedCount == 0 {
			result = api.SubscriptionResult{
				CollectionID:    lowerID,
				Subscribed:      false,
				SubscriberCount: cur.SubscriberCount,
			}
			return nil
		}
		var updated collectionDoc
		if err := col.FindOneAndUpdate(
			tx,
			bson.M{"collectionId": lowerID, "subscriberCount": bson.M{"$gt": int64(0)}},
			bson.M{"$inc": bson.M{"subscriberCount": int64(-1)}},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updated); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				result = api.SubscriptionResult{CollectionID: lowerID, Subscribed: false, SubscriberCount: 0}
				return nil
			}
			return err
		}
		result = api.SubscriptionResult{
			CollectionID:    lowerID,
			Subscribed:      false,
			SubscriberCount: updated.SubscriberCount,
		}
		return nil
	})
	return result, err
}

func (s *CollectionStore) IsSubscribed(ctx context.Context, collectionID, accountID string) (bool, error) {
	if accountID == "" || collectionID == "" {
		return false, nil
	}
	db, err := s.database()
	if err != nil {
		return false, err
	}
	n, err := db.Collection("video-collection-subscriptions", options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
		CountDocuments(ctx, bson.M{"collectionId": strings.ToLower(strings.TrimSpace(collectionID)), "accountId": accountID}, options.Count().SetLimit(1))
	return n > 0, err
}

func (s *CollectionStore) ListSubscriptions(ctx context.Context, accountID string, page, pageSize int) ([]api.SubscriptionEntry, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	subCol := db.Collection("video-collection-subscriptions", options.Collection().SetReadPreference(readpref.Primary()))
	filter := bson.M{"accountId": accountID}
	total, err := subCol.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.SubscriptionEntry{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	cur, err := subCol.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "subscribedAt", Value: -1}, {Key: "collectionId", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var subs []subscriptionDoc
	if err := cur.All(ctx, &subs); err != nil {
		return nil, 0, err
	}
	ids := make([]string, 0, len(subs))
	for _, sub := range subs {
		ids = append(ids, sub.CollectionID)
	}
	cCur, err := db.Collection("video-collections", options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
		Find(ctx, bson.M{"collectionId": bson.M{"$in": ids}})
	if err != nil {
		return nil, 0, err
	}
	defer cCur.Close(ctx)
	var docs []collectionDoc
	if err := cCur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	byID := make(map[string]collectionDoc, len(docs))
	for _, d := range docs {
		byID[d.CollectionID] = d
	}
	out := make([]api.SubscriptionEntry, 0, len(subs))
	for _, sub := range subs {
		d, ok := byID[sub.CollectionID]
		if !ok {
			continue
		}
		if d.Visibility == api.VisibilityPrivate && d.OwnerAccountID != accountID {
			continue
		}
		out = append(out, api.SubscriptionEntry{
			Collection:   toAPICollection(d),
			SubscribedAt: sub.SubscribedAt,
		})
	}
	return out, total, nil
}

func (s *CollectionStore) ListByOwnerUID(ctx context.Context, ownerUID int64, includePrivate bool, page, pageSize int) ([]api.Collection, int64, error) {
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	col := db.Collection("video-collections", options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	filter := bson.M{"ownerUid": ownerUID}
	if !includePrivate {
		filter["visibility"] = api.VisibilityPublic
	}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Collection{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "updatedAt", Value: -1}, {Key: "collectionId", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var docs []collectionDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Collection, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICollection(d))
	}
	return out, total, nil
}

func (s *CollectionStore) BatchResolveEmbeds(ctx context.Context, viewerAccountID string, ids []string) (map[string]content.EmbedCard, error) {
	if len(ids) == 0 {
		return map[string]content.EmbedCard{}, nil
	}
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	lowerIDs := make([]string, 0, len(ids))
	for _, raw := range ids {
		if id := strings.ToLower(strings.TrimSpace(raw)); id != "" {
			lowerIDs = append(lowerIDs, id)
		}
	}
	cur, err := db.Collection("video-collections", options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
		Find(ctx, bson.M{"collectionId": bson.M{"$in": lowerIDs}})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var docs []collectionDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	byID := make(map[string]collectionDoc, len(docs))
	for _, d := range docs {
		byID[strings.ToLower(d.CollectionID)] = d
	}
	out := make(map[string]content.EmbedCard, len(ids))
	for _, raw := range ids {
		key := strings.ToLower(strings.TrimSpace(raw))
		if key == "" {
			continue
		}
		d, found := byID[key]
		if !found {
			out[raw] = content.EmbedCard{Kind: "collection", ID: raw, Available: false, Reason: "not_found"}
			continue
		}
		if d.Visibility == api.VisibilityPrivate && d.OwnerAccountID != viewerAccountID {
			out[raw] = content.EmbedCard{Kind: "collection", ID: raw, Available: false, Reason: "private"}
			continue
		}
		out[raw] = content.EmbedCard{
			Kind:      "collection",
			ID:        d.CollectionID,
			Title:     d.Title,
			Summary:   d.Description,
			CoverURL:  d.Cover,
			AuthorUID: d.OwnerUID,
			Available: true,
		}
	}
	return out, nil
}

func (s *CollectionStore) ExportAccountData(ctx context.Context, accountID string) ([]byte, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	cCur, err := db.Collection("video-collections", options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
		Find(ctx, bson.M{"ownerAccountId": accountID}, options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cCur.Close(ctx)
	var ownedDocs []collectionDoc
	if err := cCur.All(ctx, &ownedDocs); err != nil {
		return nil, err
	}
	owned := make([]api.Collection, 0, len(ownedDocs))
	for _, d := range ownedDocs {
		owned = append(owned, toAPICollection(d))
	}

	sCur, err := db.Collection("video-collection-subscriptions", options.Collection().SetReadPreference(readpref.SecondaryPreferred())).
		Find(ctx, bson.M{"accountId": accountID}, options.Find().SetSort(bson.D{{Key: "subscribedAt", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer sCur.Close(ctx)
	var subDocs []subscriptionDoc
	if err := sCur.All(ctx, &subDocs); err != nil {
		return nil, err
	}
	type subExport struct {
		CollectionID string `json:"collectionId"`
		SubscribedAt int64  `json:"subscribedAt"`
	}
	subs := make([]subExport, 0, len(subDocs))
	for _, sd := range subDocs {
		subs = append(subs, subExport{CollectionID: sd.CollectionID, SubscribedAt: sd.SubscribedAt})
	}
	return json.Marshal(struct {
		OwnedCollections []api.Collection `json:"ownedCollections"`
		Subscriptions    []subExport      `json:"subscriptions"`
	}{
		OwnedCollections: owned,
		Subscriptions:    subs,
	})
}
