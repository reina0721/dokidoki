package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
)

type subscriptionDoc struct {
	AccountID string `store:"accountId"`
	TagID     int64  `store:"tagId"`
	CreatedAt int64  `store:"createdAt"`
}

func (s *Tags) Subscribe(ctx context.Context, accountID string, tagID int64, maxSubscriptions int, now int64) (canonicalTagID int64, created bool, subscriberCount int64, err error) {
	st, err := s.requireStore()
	if err != nil {
		return 0, false, 0, err
	}
	err = st.WithinTx(ctx, func(tx context.Context) error {
		canonMap, docs, err := s.resolveMergeChains(tx, st, []int64{tagID}, true)
		if err != nil {
			return err
		}
		if _, ok := docs[tagID]; !ok {
			return api.ErrNotFound
		}
		cid := canonMap[tagID]
		if cid <= 0 {
			cid = tagID
		}
		targetDoc, ok := docs[cid]
		if !ok {
			return api.ErrNotFound
		}
		canonicalTagID = cid

		subsCol := st.Collection(collectionSubscriptions)
		var existing subscriptionDoc
		findErr := subsCol.FindOne(
			tx,
			datastore.And(
				datastore.Eq("accountId", accountID),
				datastore.Eq("tagId", cid),
			),
			datastore.FindOneOptions{},
			&existing,
		)
		if findErr == nil {
			created = false
			subscriberCount = targetDoc.SubscriberCount
			return nil
		}
		if !errors.Is(findErr, datastore.ErrNotFound) {
			return findErr
		}

		if maxSubscriptions > 0 {
			curTotal, err := subsCol.Count(tx, datastore.Eq("accountId", accountID))
			if err != nil {
				return err
			}
			if curTotal >= int64(maxSubscriptions) {
				return api.ErrSubscriptionLimit
			}
		}

		upRes, err := subsCol.UpdateOne(
			tx,
			datastore.And(
				datastore.Eq("accountId", accountID),
				datastore.Eq("tagId", cid),
			),
			datastore.NewMutation().
				SetOnInsert("accountId", accountID).
				SetOnInsert("tagId", cid).
				SetOnInsert("createdAt", now),
			true,
		)
		if err != nil {
			return err
		}
		if upRes.Upserted > 0 {
			created = true
			var updated tagDoc
			if err := st.Collection(collectionTags).FindOneAndUpdate(
				tx,
				datastore.Eq("tagId", cid),
				datastore.NewMutation().Inc("subscriberCount", int64(1)),
				datastore.FindOneAndUpdateOptions{
					ReturnAfter: true,
					Projection:  []string{"subscriberCount"},
				},
				&updated,
			); err != nil {
				return err
			}
			subscriberCount = updated.SubscriberCount
			return nil
		}
		created = false
		subscriberCount = targetDoc.SubscriberCount
		return nil
	})
	if err != nil {
		return 0, false, 0, err
	}
	return canonicalTagID, created, subscriberCount, nil
}

func (s *Tags) Unsubscribe(ctx context.Context, accountID string, tagID int64, _ int64) (canonicalTagID int64, removed bool, subscriberCount int64, err error) {
	st, err := s.requireStore()
	if err != nil {
		return 0, false, 0, err
	}
	err = st.WithinTx(ctx, func(tx context.Context) error {
		canonMap, docs, err := s.resolveMergeChains(tx, st, []int64{tagID}, true)
		if err != nil {
			return err
		}
		if _, ok := docs[tagID]; !ok {
			return api.ErrNotFound
		}
		cid := canonMap[tagID]
		if cid <= 0 {
			cid = tagID
		}
		targetDoc, ok := docs[cid]
		if !ok {
			return api.ErrNotFound
		}
		canonicalTagID = cid

		deleted, err := st.Collection(collectionSubscriptions).DeleteOne(
			tx,
			datastore.And(
				datastore.Eq("accountId", accountID),
				datastore.Eq("tagId", cid),
			),
		)
		if err != nil {
			return err
		}
		if deleted > 0 {
			removed = true
			var updated tagDoc
			uErr := st.Collection(collectionTags).FindOneAndUpdate(
				tx,
				datastore.And(
					datastore.Eq("tagId", cid),
					datastore.Gt("subscriberCount", int64(0)),
				),
				datastore.NewMutation().Inc("subscriberCount", int64(-1)),
				datastore.FindOneAndUpdateOptions{
					ReturnAfter: true,
					Projection:  []string{"subscriberCount"},
				},
				&updated,
			)
			if errors.Is(uErr, datastore.ErrNotFound) {
				subscriberCount = 0
				return nil
			}
			if uErr != nil {
				return uErr
			}
			subscriberCount = max(int64(0), updated.SubscriberCount)
			return nil
		}
		removed = false
		subscriberCount = targetDoc.SubscriberCount
		return nil
	})
	if err != nil {
		return 0, false, 0, err
	}
	return canonicalTagID, removed, subscriberCount, nil
}

func (s *Tags) IsSubscribed(ctx context.Context, accountID string, tagID int64) (bool, error) {
	if accountID == "" || tagID <= 0 {
		return false, nil
	}
	st, err := s.requireStore()
	if err != nil {
		return false, err
	}
	var doc subscriptionDoc
	err = st.Collection(collectionSubscriptions).FindOne(
		ctx,
		datastore.And(
			datastore.Eq("accountId", accountID),
			datastore.Eq("tagId", tagID),
		),
		datastore.FindOneOptions{Projection: []string{"_id"}},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Tags) ListSubscribedTags(ctx context.Context, accountID string, acceptedLocales []string, page, pageSize int) ([]api.SubscribedTag, int64, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	subsCol := st.Collection(collectionSubscriptions)
	filter := datastore.Eq("accountId", accountID)
	total, err := subsCol.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.SubscribedTag{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	var subs []subscriptionDoc
	if err := subsCol.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Asc("tagId")},
		Skip:  skip,
		Limit: int64(pageSize),
	}, &subs); err != nil {
		return nil, 0, err
	}
	ids := make([]int64, 0, len(subs))
	for _, sub := range subs {
		ids = append(ids, sub.TagID)
	}
	docs, err := s.fetchDocsByIDs(ctx, st, ids, nil)
	if err != nil {
		return nil, 0, err
	}
	out := make([]api.SubscribedTag, 0, len(subs))
	for _, sub := range subs {
		doc, ok := docs[sub.TagID]
		if !ok {
			continue
		}
		out = append(out, api.SubscribedTag{
			Tag:          toAPITag(doc, acceptedLocales),
			SubscribedAt: sub.CreatedAt,
		})
	}
	return out, total, nil
}

func (s *Tags) ExportSubscribedTags(ctx context.Context, accountID string) ([]api.SubscribedTag, error) {
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	var subs []subscriptionDoc
	if err := st.Collection(collectionSubscriptions).Find(
		ctx,
		datastore.Eq("accountId", accountID),
		datastore.FindOptions{
			Sort: []datastore.SortField{datastore.Desc("createdAt"), datastore.Asc("tagId")},
		},
		&subs,
	); err != nil {
		return nil, err
	}
	if len(subs) == 0 {
		return []api.SubscribedTag{}, nil
	}
	ids := make([]int64, 0, len(subs))
	for _, sub := range subs {
		ids = append(ids, sub.TagID)
	}
	docs, err := s.fetchDocsByIDs(ctx, st, ids, nil)
	if err != nil {
		return nil, err
	}
	out := make([]api.SubscribedTag, 0, len(subs))
	for _, sub := range subs {
		doc, ok := docs[sub.TagID]
		if !ok {
			continue
		}
		out = append(out, api.SubscribedTag{
			Tag:          toAPITag(doc, nil),
			SubscribedAt: sub.CreatedAt,
		})
	}
	return out, nil
}

func (s *Tags) CleanupAccountSubscriptions(ctx context.Context, accountID string) error {
	if accountID == "" {
		return nil
	}
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	return st.WithinTx(ctx, func(tx context.Context) error {
		subsCol := st.Collection(collectionSubscriptions)
		var rows []struct {
			TagID int64 `store:"tagId"`
		}
		if err := subsCol.Find(
			tx,
			datastore.Eq("accountId", accountID),
			datastore.FindOptions{Projection: []string{"tagId"}},
			&rows,
		); err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		if _, err := subsCol.DeleteMany(tx, datastore.Eq("accountId", accountID)); err != nil {
			return err
		}
		tagIDs := make([]int64, 0, len(rows))
		for _, r := range rows {
			if r.TagID > 0 {
				tagIDs = append(tagIDs, r.TagID)
			}
		}
		if len(tagIDs) > 0 {
			if _, err := st.Collection(collectionTags).UpdateMany(
				tx,
				datastore.And(
					datastore.In("tagId", tagIDs),
					datastore.Gt("subscriberCount", int64(0)),
				),
				datastore.NewMutation().Inc("subscriberCount", int64(-1)),
			); err != nil {
				return err
			}
		}
		return nil
	})
}
