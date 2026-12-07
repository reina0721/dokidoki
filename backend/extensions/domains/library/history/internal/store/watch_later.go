package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	collectionWatchLater      = "watch-later-items"
	libraryConfigNamespace    = "library"
	defaultWatchLaterMaxItems = 200
)

type watchLaterDoc struct {
	AccountID  string `bson:"accountId"`
	UID        int64  `bson:"uid"`
	TargetType string `bson:"targetType"`
	TargetID   string `bson:"targetId"`
	Position   int64  `bson:"position"`
	Title      string `bson:"title,omitempty"`
	Cover      string `bson:"cover,omitempty"`
	Note       string `bson:"note,omitempty"`
	AddedAt    int64  `bson:"addedAt"`
	UpdatedAt  int64  `bson:"updatedAt"`
}

type watchLaterConfig struct {
	WatchLaterMaxItems int
}

type WatchLaterRepo struct {
	conn       docconn.Connection
	tx         transaction.Transactor
	runtimeCfg runtimecfg.Reader
}

func NewWatchLaterRepo(conn docconn.Connection, tx transaction.Transactor, runtimeCfg runtimecfg.Reader) WatchLaterRepo {
	return WatchLaterRepo{conn: conn, tx: tx, runtimeCfg: runtimeCfg}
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
	if r.tx != nil {
		return r.tx.Within(ctx, fn)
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
	db, err := database(r.conn)
	if err != nil {
		return api.WatchLaterItem{}, false, err
	}
	col := db.Collection(collectionWatchLater)
	match := bson.M{
		"accountId":  in.AccountID,
		"targetType": in.TargetType,
		"targetId":   in.TargetID,
	}

	var existing watchLaterDoc
	findErr := col.FindOne(ctx, match).Decode(&existing)
	if findErr == nil {
		set := bson.M{
			"uid":       in.UID,
			"updatedAt": in.Now,
		}
		if in.Title != nil {
			set["title"] = *in.Title
		}
		if in.Cover != nil {
			set["cover"] = *in.Cover
		}
		if in.Note != nil {
			set["note"] = *in.Note
		}
		var updated watchLaterDoc
		if err := col.FindOneAndUpdate(
			ctx,
			match,
			bson.M{"$set": set},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updated); err != nil {
			return api.WatchLaterItem{}, false, err
		}
		return toWatchLaterAPI(updated), false, nil
	}
	if !errors.Is(findErr, mongo.ErrNoDocuments) {
		return api.WatchLaterItem{}, false, findErr
	}

	maxItems := r.maxQueueSize(ctx)
	count, err := col.CountDocuments(ctx, bson.M{"accountId": in.AccountID})
	if err != nil {
		return api.WatchLaterItem{}, false, err
	}
	if int(count) >= maxItems {
		return api.WatchLaterItem{}, false, api.ErrWatchLaterFull
	}

	var tail struct {
		Position int64 `bson:"position"`
	}
	tailErr := col.FindOne(
		ctx,
		bson.M{"accountId": in.AccountID},
		options.FindOne().SetSort(bson.D{{Key: "position", Value: -1}}).SetProjection(bson.M{"position": 1}),
	).Decode(&tail)
	if tailErr != nil && !errors.Is(tailErr, mongo.ErrNoDocuments) {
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

	if _, err := col.InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			var dup watchLaterDoc
			if fErr := col.FindOne(ctx, match).Decode(&dup); fErr != nil {
				return api.WatchLaterItem{}, false, fErr
			}
			return toWatchLaterAPI(dup), false, nil
		}
		return api.WatchLaterItem{}, false, err
	}
	return toWatchLaterAPI(doc), true, nil
}

func (r WatchLaterRepo) Remove(ctx context.Context, accountID, targetType, targetID string) (bool, error) {
	db, err := database(r.conn)
	if err != nil {
		return false, err
	}
	res, err := db.Collection(collectionWatchLater).DeleteOne(ctx, bson.M{
		"accountId":  accountID,
		"targetType": targetType,
		"targetId":   targetID,
	})
	if err != nil {
		return false, err
	}
	return res != nil && res.DeletedCount > 0, nil
}

func (r WatchLaterRepo) Clear(ctx context.Context, accountID string) error {
	db, err := database(r.conn)
	if err != nil {
		return err
	}
	_, err = db.Collection(collectionWatchLater).DeleteMany(ctx, bson.M{"accountId": accountID})
	return err
}

func (r WatchLaterRepo) List(ctx context.Context, q api.WatchLaterListQuery) ([]api.WatchLaterItem, int64, error) {
	db, err := database(r.conn)
	if err != nil {
		return nil, 0, err
	}
	col := db.Collection(collectionWatchLater)
	filter := bson.M{"accountId": q.AccountID}
	if q.TargetType != "" {
		filter["targetType"] = q.TargetType
	}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.WatchLaterItem{}, 0, nil
	}
	sortSpec := bson.D{{Key: "position", Value: 1}, {Key: "addedAt", Value: 1}}
	if q.Sort == api.WatchLaterSortAddedAt {
		sortSpec = bson.D{{Key: "addedAt", Value: -1}, {Key: "position", Value: 1}}
	}
	skip := int64((q.Page - 1) * q.PageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(sortSpec).
		SetSkip(skip).
		SetLimit(int64(q.PageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = cur.Close(ctx) // Watch-later cursor drained or errored; close error cannot alter decoded items.
	}()
	var docs []watchLaterDoc
	if err := cur.All(ctx, &docs); err != nil {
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
	db, err := database(r.conn)
	if err != nil {
		return 0, err
	}
	var updated int
	err = r.withTx(ctx, func(tx context.Context) error {
		col := db.Collection(collectionWatchLater)
		count := 0
		for _, item := range items {
			res, uErr := col.UpdateOne(
				tx,
				bson.M{
					"accountId":  accountID,
					"targetType": item.TargetType,
					"targetId":   item.TargetID,
				},
				bson.M{"$set": bson.M{
					"position":  item.Position,
					"updatedAt": now,
				}},
			)
			if uErr != nil {
				return uErr
			}
			if res != nil && res.MatchedCount > 0 {
				count++
			}
		}
		updated = count
		return nil
	})
	return updated, err
}
