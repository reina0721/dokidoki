package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/collections/api"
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
	VideoUUID     string `store:"videoUuid"`
	EpisodeNumber int    `store:"episodeNumber"`
	SortOrder     int    `store:"sortOrder"`
	CustomTitle   string `store:"customTitle,omitempty"`
}

type seasonDoc struct {
	SeasonNumber int          `store:"seasonNumber"`
	Title        string       `store:"title"`
	Episodes     []episodeDoc `store:"episodes"`
}

type collectionDoc struct {
	CollectionID    string      `store:"collectionId"`
	OwnerAccountID  string      `store:"ownerAccountId"`
	OwnerUID        int64       `store:"ownerUid"`
	Kind            string      `store:"kind"`
	Title           string      `store:"title"`
	Description     string      `store:"description,omitempty"`
	Cover           string      `store:"cover,omitempty"`
	Visibility      string      `store:"visibility"`
	Seasons         []seasonDoc `store:"seasons"`
	SubscriberCount int64       `store:"subscriberCount"`
	CreatedAt       int64       `store:"createdAt"`
	UpdatedAt       int64       `store:"updatedAt"`
}

type subscriptionDoc struct {
	CollectionID string `store:"collectionId"`
	AccountID    string `store:"accountId"`
	SubscribedAt int64  `store:"subscribedAt"`
}

type CollectionStore struct {
	Store      datastore.Store
	References AssetReferences
	Clock      clock.Source
}

func (s *CollectionStore) requireStore() (datastore.Store, error) {
	if s == nil || s.Store == nil {
		return nil, errors.New("collections datastore unavailable")
	}
	return s.Store, nil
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
	st, err := s.requireStore()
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
	err = st.WithinTx(ctx, func(tx context.Context) error {
		if err := st.Collection(CollectionsCollection).InsertOne(tx, doc); err != nil {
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
	st, err := s.requireStore()
	if err != nil {
		return api.Collection{}, err
	}
	var doc collectionDoc
	err = st.Collection(CollectionsCollection).FindOne(
		ctx,
		datastore.Eq("collectionId", strings.ToLower(strings.TrimSpace(collectionID))),
		datastore.FindOneOptions{},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Collection{}, api.ErrNotFound
	}
	if err != nil {
		return api.Collection{}, err
	}
	return toAPICollection(doc), nil
}

func (s *CollectionStore) Update(ctx context.Context, in api.UpdateInput) (api.Collection, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Collection{}, err
	}
	lowerID := strings.ToLower(strings.TrimSpace(in.CollectionID))
	var updated collectionDoc
	err = st.WithinTx(ctx, func(tx context.Context) error {
		col := st.Collection(CollectionsCollection)
		var cur collectionDoc
		if err := col.FindOne(tx, datastore.Eq("collectionId", lowerID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.OwnerAccountID != in.ActorAccountID {
			return api.ErrForbidden
		}
		mut := datastore.NewMutation().Set("updatedAt", in.Now)
		if in.Kind != nil {
			mut = mut.Set("kind", *in.Kind)
		}
		if in.Title != nil {
			mut = mut.Set("title", *in.Title)
		}
		if in.Description != nil {
			mut = mut.Set("description", *in.Description)
		}
		if in.Cover != nil {
			mut = mut.Set("cover", *in.Cover)
		}
		if in.Visibility != nil {
			mut = mut.Set("visibility", *in.Visibility)
		}
		if err := col.FindOneAndUpdate(
			tx,
			datastore.Eq("collectionId", lowerID),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		); err != nil {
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
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	lowerID := strings.ToLower(strings.TrimSpace(collectionID))
	return st.WithinTx(ctx, func(tx context.Context) error {
		col := st.Collection(CollectionsCollection)
		var cur collectionDoc
		if err := col.FindOne(tx, datastore.Eq("collectionId", lowerID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.OwnerAccountID != actorAccountID {
			return api.ErrForbidden
		}
		if _, err := col.DeleteOne(tx, datastore.Eq("collectionId", lowerID)); err != nil {
			return err
		}
		if _, err := st.Collection(SubscriptionsCollection).DeleteMany(tx, datastore.Eq("collectionId", lowerID)); err != nil {
			return err
		}
		if s.References != nil && cur.Cover != "" {
			_ = s.References.Mark(tx, "collection/"+lowerID, "archived") // Best-effort archival mark when deleting a collection.
		}
		return nil
	})
}

func (s *CollectionStore) ReplaceSeasons(ctx context.Context, collectionID, actorAccountID string, seasons []api.Season, now int64) (api.Collection, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Collection{}, err
	}
	lowerID := strings.ToLower(strings.TrimSpace(collectionID))
	var updated collectionDoc
	err = st.WithinTx(ctx, func(tx context.Context) error {
		col := st.Collection(CollectionsCollection)
		var cur collectionDoc
		if err := col.FindOne(tx, datastore.Eq("collectionId", lowerID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.OwnerAccountID != actorAccountID {
			return api.ErrForbidden
		}
		return col.FindOneAndUpdate(
			tx,
			datastore.Eq("collectionId", lowerID),
			datastore.NewMutation().
				Set("seasons", toSeasonDocs(seasons)).
				Set("updatedAt", now),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
	})
	if err != nil {
		return api.Collection{}, err
	}
	return toAPICollection(updated), nil
}

func (s *CollectionStore) Subscribe(ctx context.Context, collectionID, accountID string, now int64) (api.SubscriptionResult, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.SubscriptionResult{}, err
	}
	lowerID := strings.ToLower(strings.TrimSpace(collectionID))
	var result api.SubscriptionResult
	err = st.WithinTx(ctx, func(tx context.Context) error {
		col := st.Collection(CollectionsCollection)
		var cur collectionDoc
		if err := col.FindOne(tx, datastore.Eq("collectionId", lowerID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		if cur.Visibility == api.VisibilityPrivate && cur.OwnerAccountID != accountID {
			return api.ErrForbidden
		}
		subCol := st.Collection(SubscriptionsCollection)
		upRes, upErr := subCol.UpdateOne(
			tx,
			datastore.And(
				datastore.Eq("collectionId", lowerID),
				datastore.Eq("accountId", accountID),
			),
			datastore.NewMutation().
				SetOnInsert("collectionId", lowerID).
				SetOnInsert("accountId", accountID).
				SetOnInsert("subscribedAt", now),
			true,
		)
		if upErr != nil {
			return upErr
		}
		if upRes.Upserted == 0 {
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
			datastore.Eq("collectionId", lowerID),
			datastore.NewMutation().Inc("subscriberCount", int64(1)),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		); err != nil {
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
	st, err := s.requireStore()
	if err != nil {
		return api.SubscriptionResult{}, err
	}
	lowerID := strings.ToLower(strings.TrimSpace(collectionID))
	var result api.SubscriptionResult
	err = st.WithinTx(ctx, func(tx context.Context) error {
		col := st.Collection(CollectionsCollection)
		var cur collectionDoc
		if err := col.FindOne(tx, datastore.Eq("collectionId", lowerID), datastore.FindOneOptions{}, &cur); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return err
		}
		subCol := st.Collection(SubscriptionsCollection)
		deleted, err := subCol.DeleteOne(tx, datastore.And(
			datastore.Eq("collectionId", lowerID),
			datastore.Eq("accountId", accountID),
		))
		if err != nil {
			return err
		}
		if deleted == 0 {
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
			datastore.And(
				datastore.Eq("collectionId", lowerID),
				datastore.Gt("subscriberCount", int64(0)),
			),
			datastore.NewMutation().Inc("subscriberCount", int64(-1)),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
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
	st, err := s.requireStore()
	if err != nil {
		return false, err
	}
	n, err := st.Collection(SubscriptionsCollection).Count(
		ctx,
		datastore.And(
			datastore.Eq("collectionId", strings.ToLower(strings.TrimSpace(collectionID))),
			datastore.Eq("accountId", accountID),
		),
	)
	return n > 0, err
}

func (s *CollectionStore) ListSubscriptions(ctx context.Context, accountID string, page, pageSize int) ([]api.SubscriptionEntry, int64, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	subCol := st.Collection(SubscriptionsCollection)
	filter := datastore.Eq("accountId", accountID)
	total, err := subCol.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.SubscriptionEntry{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	var subs []subscriptionDoc
	if err := subCol.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("subscribedAt"), datastore.Desc("collectionId")},
			Skip:  skip,
			Limit: int64(pageSize),
		},
		&subs,
	); err != nil {
		return nil, 0, err
	}
	ids := make([]string, 0, len(subs))
	for _, sub := range subs {
		ids = append(ids, sub.CollectionID)
	}
	var docs []collectionDoc
	if len(ids) > 0 {
		if err := st.Collection(CollectionsCollection).Find(
			ctx,
			datastore.In("collectionId", ids),
			datastore.FindOptions{},
			&docs,
		); err != nil {
			return nil, 0, err
		}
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
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	col := st.Collection(CollectionsCollection)
	filter := datastore.Eq("ownerUid", ownerUID)
	if !includePrivate {
		filter = datastore.And(filter, datastore.Eq("visibility", api.VisibilityPublic))
	}
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Collection{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	var docs []collectionDoc
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("updatedAt"), datastore.Desc("collectionId")},
			Skip:  skip,
			Limit: int64(pageSize),
		},
		&docs,
	); err != nil {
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
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	lowerIDs := make([]string, 0, len(ids))
	for _, raw := range ids {
		if id := strings.ToLower(strings.TrimSpace(raw)); id != "" {
			lowerIDs = append(lowerIDs, id)
		}
	}
	var docs []collectionDoc
	if len(lowerIDs) > 0 {
		if err := st.Collection(CollectionsCollection).Find(
			ctx,
			datastore.In("collectionId", lowerIDs),
			datastore.FindOptions{},
			&docs,
		); err != nil {
			return nil, err
		}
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
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	var ownedDocs []collectionDoc
	if err := st.Collection(CollectionsCollection).Find(
		ctx,
		datastore.Eq("ownerAccountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}},
		&ownedDocs,
	); err != nil {
		return nil, err
	}
	owned := make([]api.Collection, 0, len(ownedDocs))
	for _, d := range ownedDocs {
		owned = append(owned, toAPICollection(d))
	}

	var subDocs []subscriptionDoc
	if err := st.Collection(SubscriptionsCollection).Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("subscribedAt")}},
		&subDocs,
	); err != nil {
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
