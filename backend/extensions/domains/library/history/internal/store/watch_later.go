package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
)

const (
	collectionWatchLater      = "watch-later-items"
	libraryConfigNamespace    = "library"
	defaultWatchLaterMaxItems = 200
)

type watchLaterDoc struct {
	AccountID  string `store:"accountId"`
	UID        int64  `store:"uid"`
	TargetType string `store:"targetType"`
	TargetID   string `store:"targetId"`
	Position   int64  `store:"position"`
	Title      string `store:"title,omitempty"`
	Cover      string `store:"cover,omitempty"`
	Note       string `store:"note,omitempty"`
	AddedAt    int64  `store:"addedAt"`
	UpdatedAt  int64  `store:"updatedAt"`
}

type watchLaterConfig struct {
	WatchLaterMaxItems int
}

type WatchLaterRepo struct {
	store      datastore.Store
	runtimeCfg runtimecfg.Reader
}

func NewWatchLaterRepo(store datastore.Store, runtimeCfg runtimecfg.Reader) WatchLaterRepo {
	return WatchLaterRepo{store: store, runtimeCfg: runtimeCfg}
}

func (r WatchLaterRepo) maxQueueSize(ctx context.Context) int {
	cfg, _, err := runtimecfg.Load(ctx, r.runtimeCfg, libraryConfigNamespace, watchLaterConfig{
		WatchLaterMaxItems: defaultWatchLaterMaxItems,
	})
	if err != nil || cfg.WatchLaterMaxItems < 1 {
		return defaultWatchLaterMaxItems
	}
	return cfg.WatchLaterMaxItems
}

func (r WatchLaterRepo) withTx(ctx context.Context, fn func(context.Context) error) error {
	if r.store != nil {
		return r.store.WithinTx(ctx, fn)
	}
	return fn(ctx)
}

func toWatchLaterAPI(d watchLaterDoc) api.WatchLaterItem {
	return api.WatchLaterItem{
		AccountID:  d.AccountID,
		UID:        d.UID,
		TargetType: d.TargetType,
		TargetID:   d.TargetID,
		Position:   d.Position,
		Title:      d.Title,
		Cover:      d.Cover,
		Note:       d.Note,
		AddedAt:    d.AddedAt,
		UpdatedAt:  d.UpdatedAt,
	}
}

// Enqueue idempotently appends an item to the user's watch-later queue while enforcing
// the dynamic watchLaterMaxItems capacity limit from runtimecfg "library".
func (r WatchLaterRepo) Enqueue(ctx context.Context, in api.WatchLaterEnqueueInput) (api.WatchLaterItem, bool, error) {
	col, err := collection(r.store, collectionWatchLater)
	if err != nil {
		return api.WatchLaterItem{}, false, err
	}
	match := datastore.And(
		datastore.Eq("accountId", in.AccountID),
		datastore.Eq("targetType", in.TargetType),
		datastore.Eq("targetId", in.TargetID),
	)

	var existing watchLaterDoc
	findErr := col.FindOne(ctx, match, datastore.FindOneOptions{}, &existing)
	if findErr == nil {
		mut := datastore.NewMutation().
			Set("uid", in.UID).
			Set("updatedAt", in.Now)
		if in.Title != nil {
			mut = mut.Set("title", *in.Title)
		}
		if in.Cover != nil {
			mut = mut.Set("cover", *in.Cover)
		}
		if in.Note != nil {
			mut = mut.Set("note", *in.Note)
		}
		var updated watchLaterDoc
		if err := col.FindOneAndUpdate(ctx, match, mut, datastore.FindOneAndUpdateOptions{ReturnAfter: true}, &updated); err != nil {
			return api.WatchLaterItem{}, false, err
		}
		return toWatchLaterAPI(updated), false, nil
	}
	if !errors.Is(findErr, datastore.ErrNotFound) {
		return api.WatchLaterItem{}, false, findErr
	}

	maxItems := r.maxQueueSize(ctx)
	count, err := col.Count(ctx, datastore.Eq("accountId", in.AccountID))
	if err != nil {
		return api.WatchLaterItem{}, false, err
	}
	if int(count) >= maxItems {
		return api.WatchLaterItem{}, false, api.ErrWatchLaterFull
	}

	var tail struct {
		Position int64 `store:"position"`
	}
	tailErr := col.FindOne(
		ctx,
		datastore.Eq("accountId", in.AccountID),
		datastore.FindOneOptions{
			Sort:       []datastore.SortField{datastore.Desc("position")},
			Projection: []string{"position"},
		},
		&tail,
	)
	if tailErr != nil && !errors.Is(tailErr, datastore.ErrNotFound) {
		return api.WatchLaterItem{}, false, tailErr
	}

	doc := watchLaterDoc{
		AccountID:  in.AccountID,
		UID:        in.UID,
		TargetType: in.TargetType,
		TargetID:   in.TargetID,
		Position:   tail.Position + 1,
		AddedAt:    in.Now,
		UpdatedAt:  in.Now,
	}
	if in.Title != nil {
		doc.Title = *in.Title
	}
	if in.Cover != nil {
		doc.Cover = *in.Cover
	}
	if in.Note != nil {
		doc.Note = *in.Note
	}

	if err := col.InsertOne(ctx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			var dup watchLaterDoc
			if fErr := col.FindOne(ctx, match, datastore.FindOneOptions{}, &dup); fErr != nil {
				return api.WatchLaterItem{}, false, fErr
			}
			return toWatchLaterAPI(dup), false, nil
		}
		return api.WatchLaterItem{}, false, err
	}
	return toWatchLaterAPI(doc), true, nil
}

func (r WatchLaterRepo) Remove(ctx context.Context, accountID, targetType, targetID string) (bool, error) {
	col, err := collection(r.store, collectionWatchLater)
	if err != nil {
		return false, err
	}
	deleted, err := col.DeleteOne(ctx, datastore.And(
		datastore.Eq("accountId", accountID),
		datastore.Eq("targetType", targetType),
		datastore.Eq("targetId", targetID),
	))
	if err != nil {
		return false, err
	}
	return deleted > 0, nil
}

func (r WatchLaterRepo) Clear(ctx context.Context, accountID string) error {
	col, err := collection(r.store, collectionWatchLater)
	if err != nil {
		return err
	}
	_, err = col.DeleteMany(ctx, datastore.Eq("accountId", accountID))
	return err
}

func (r WatchLaterRepo) List(ctx context.Context, q api.WatchLaterListQuery) ([]api.WatchLaterItem, int64, error) {
	col, err := collection(r.store, collectionWatchLater)
	if err != nil {
		return nil, 0, err
	}
	filter := datastore.Eq("accountId", q.AccountID)
	if q.TargetType != "" {
		filter = datastore.And(filter, datastore.Eq("targetType", q.TargetType))
	}
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.WatchLaterItem{}, 0, nil
	}
	sortSpec := []datastore.SortField{datastore.Asc("position"), datastore.Asc("addedAt")}
	if q.Sort == api.WatchLaterSortAddedAt {
		sortSpec = []datastore.SortField{datastore.Desc("addedAt"), datastore.Asc("position")}
	}
	skip := int64((q.Page - 1) * q.PageSize)
	var docs []watchLaterDoc
	err = col.Find(ctx, filter, datastore.FindOptions{
		Sort:  sortSpec,
		Skip:  skip,
		Limit: int64(q.PageSize),
	}, &docs)
	if err != nil {
		return nil, 0, err
	}
	out := make([]api.WatchLaterItem, 0, len(docs))
	for _, d := range docs {
		out = append(out, toWatchLaterAPI(d))
	}
	return out, total, nil
}

func (r WatchLaterRepo) Reorder(ctx context.Context, accountID string, items []api.WatchLaterReorderItem, now int64) (int, error) {
	if len(items) == 0 {
		return 0, nil
	}
	col, err := collection(r.store, collectionWatchLater)
	if err != nil {
		return 0, err
	}
	var updated int
	err = r.withTx(ctx, func(txCtx context.Context) error {
		count := 0
		for _, item := range items {
			res, uErr := col.UpdateOne(
				txCtx,
				datastore.And(
					datastore.Eq("accountId", accountID),
					datastore.Eq("targetType", item.TargetType),
					datastore.Eq("targetId", item.TargetID),
				),
				datastore.NewMutation().
					Set("position", item.Position).
					Set("updatedAt", now),
				false,
			)
			if uErr != nil {
				return uErr
			}
			if res.Matched > 0 {
				count++
			}
		}
		updated = count
		return nil
	})
	return updated, err
}
