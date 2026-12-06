package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type ResolvedVideo = struct {
	VideoUUID       string
	VideoID         int64
	ShortCode       string
	AuthorAccountID string
	AuthorUID       int64
	Published       bool
}

type VideoResolver interface {
	Resolve(ctx context.Context, ref string) (ResolvedVideo, bool, error)
}

type RuleSet = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}

type ContentPolicy interface {
	ForAccount(context.Context, string) (RuleSet, error)
	TextFilter(context.Context, string) (func(string) bool, error)
}

type BlockRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

type DanmakuStore struct {
	DB        dbconn.Connection
	Tx        transaction.Transactor
	Resolver  VideoResolver
	Blocking  ContentPolicy
	Relations BlockRelations
}

type danmakuDoc struct {
	DanmakuID     string  `bson:"danmakuId"`
	VideoUUID     string  `bson:"videoUuid"`
	VideoID       int64   `bson:"videoId"`
	AccountID     string  `bson:"accountId"`
	UID           int64   `bson:"uid"`
	TimeSeconds   float64 `bson:"timeSeconds"`
	Text          string  `bson:"text"`
	Color         string  `bson:"color"`
	Mode          string  `bson:"mode"`
	FontSize      string  `bson:"fontSize"`
	EnableRainbow bool    `bson:"enableRainbow,omitempty"`
	CreatedAt     int64   `bson:"createdAt"`
}

type removedDanmakuDoc struct {
	DanmakuID     string  `bson:"danmakuId"`
	VideoUUID     string  `bson:"videoUuid"`
	VideoID       int64   `bson:"videoId"`
	AccountID     string  `bson:"accountId"`
	UID           int64   `bson:"uid"`
	TimeSeconds   float64 `bson:"timeSeconds"`
	Text          string  `bson:"text"`
	Color         string  `bson:"color"`
	Mode          string  `bson:"mode"`
	FontSize      string  `bson:"fontSize"`
	EnableRainbow bool    `bson:"enableRainbow,omitempty"`
	CreatedAt     int64   `bson:"createdAt"`
	RemovedAt     int64   `bson:"removedAt"`
	RemovedBy     string  `bson:"removedBy"`
}

func toAPIItem(d danmakuDoc) api.Item {
	return api.Item{
		DanmakuID:     d.DanmakuID,
		VideoUUID:     d.VideoUUID,
		VideoID:       d.VideoID,
		AccountID:     d.AccountID,
		TimeSeconds:   d.TimeSeconds,
		Text:          d.Text,
		Color:         d.Color,
		Mode:          d.Mode,
		FontSize:      d.FontSize,
		EnableRainbow: d.EnableRainbow,
		CreatedAt:     d.CreatedAt,
	}
}

func (s *DanmakuStore) database() (*mongo.Database, error) {
	db := dbconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("danmaku database unavailable")
	}
	return db, nil
}

func (s *DanmakuStore) col() (*mongo.Collection, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	return db.Collection("danmakus"), nil
}

func (s *DanmakuStore) readCol() (*mongo.Collection, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	return db.Collection("danmakus", options.Collection().SetReadPreference(readpref.SecondaryPreferred())), nil
}

func (s *DanmakuStore) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.Tx != nil {
		return s.Tx.Within(ctx, fn)
	}
	return fn(ctx)
}

func (s *DanmakuStore) resolveVideo(ctx context.Context, ref string) (ResolvedVideo, error) {
	if s.Resolver == nil {
		return ResolvedVideo{}, errors.New("video resolver unavailable")
	}
	v, found, err := s.Resolver.Resolve(ctx, ref)
	if err != nil {
		return ResolvedVideo{}, err
	}
	if !found || !v.Published {
		return ResolvedVideo{}, api.ErrVideoNotFound
	}
	return v, nil
}

func (s *DanmakuStore) Emit(ctx context.Context, in api.EmitInput) (api.Item, error) {
	v, err := s.resolveVideo(ctx, in.VideoRef)
	if err != nil {
		return api.Item{}, err
	}
	if s.Relations != nil && v.AuthorAccountID != "" && v.AuthorAccountID != in.AccountID {
		blocked, byOther, _, err := s.Relations.BlockRelations(ctx, in.AccountID, v.AuthorAccountID, v.AuthorUID)
		if err != nil {
			return api.Item{}, err
		}
		if blocked || byOther {
			return api.Item{}, api.ErrBlocked
		}
	}
	id, err := entropy.UUIDv7(nil)
	if err != nil {
		return api.Item{}, err
	}
	col, err := s.col()
	if err != nil {
		return api.Item{}, err
	}
	doc := danmakuDoc{
		DanmakuID:     id,
		VideoUUID:     v.VideoUUID,
		VideoID:       v.VideoID,
		AccountID:     in.AccountID,
		UID:           in.UID,
		TimeSeconds:   in.TimeSeconds,
		Text:          in.Text,
		Color:         in.Color,
		Mode:          in.Mode,
		FontSize:      in.FontSize,
		EnableRainbow: in.EnableRainbow,
		CreatedAt:     in.Now,
	}
	if _, err := col.InsertOne(ctx, doc); err != nil {
		return api.Item{}, err
	}
	return toAPIItem(doc), nil
}

func (s *DanmakuStore) Delete(ctx context.Context, danmakuID, actorAccountID string, isAdmin bool, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	col := db.Collection("danmakus")
	var doc danmakuDoc
	err = col.FindOne(ctx, bson.M{"danmakuId": danmakuID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !isAdmin && doc.AccountID != actorAccountID {
		allowed := false
		if s.Resolver != nil && doc.VideoUUID != "" {
			if v, found, rErr := s.Resolver.Resolve(ctx, doc.VideoUUID); rErr == nil && found && v.AuthorAccountID == actorAccountID {
				allowed = true
			}
		}
		if !allowed {
			return api.ErrForbidden
		}
	}
	archived := removedDanmakuDoc{
		DanmakuID:     doc.DanmakuID,
		VideoUUID:     doc.VideoUUID,
		VideoID:       doc.VideoID,
		AccountID:     doc.AccountID,
		UID:           doc.UID,
		TimeSeconds:   doc.TimeSeconds,
		Text:          doc.Text,
		Color:         doc.Color,
		Mode:          doc.Mode,
		FontSize:      doc.FontSize,
		EnableRainbow: doc.EnableRainbow,
		CreatedAt:     doc.CreatedAt,
		RemovedAt:     now,
		RemovedBy:     actorAccountID,
	}
	return s.withTx(ctx, func(tx context.Context) error {
		res, err := col.DeleteOne(tx, bson.M{"danmakuId": danmakuID})
		if err != nil {
			return err
		}
		if res.DeletedCount == 0 {
			return api.ErrNotFound
		}
		_, err = db.Collection("removed-danmakus").InsertOne(tx, archived)
		if mongo.IsDuplicateKeyError(err) {
			return nil
		}
		return err
	})
}

func (s *DanmakuStore) List(ctx context.Context, q api.RangeQuery) ([]api.Item, error) {
	v, err := s.resolveVideo(ctx, q.VideoRef)
	if err != nil {
		return nil, err
	}
	col, err := s.readCol()
	if err != nil {
		return nil, err
	}
	filter := bson.M{"videoUuid": v.VideoUUID}
	if q.FromSeconds != nil || q.ToSeconds != nil {
		rng := bson.M{}
		if q.FromSeconds != nil {
			rng["$gte"] = *q.FromSeconds
		}
		if q.ToSeconds != nil {
			rng["$lte"] = *q.ToSeconds
		}
		filter["timeSeconds"] = rng
	}
	var textMatch func(string) bool
	if q.ViewerAccountID != "" && s.Blocking != nil {
		if rules, e := s.Blocking.ForAccount(ctx, q.ViewerAccountID); e == nil {
			var blocked []string
			for _, a := range rules.Authors {
				if a != nil && *a != "" {
					blocked = append(blocked, *a)
				}
			}
			if len(blocked) > 0 {
				filter["accountId"] = bson.M{"$nin": blocked}
			}
		}
		textMatch, _ = s.Blocking.TextFilter(ctx, q.ViewerAccountID)
	}
	limit := int64(q.Limit)
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	sortSpec := bson.D{{Key: "timeSeconds", Value: 1}, {Key: "createdAt", Value: 1}}
	fetch := func(skip int64) ([]danmakuDoc, error) {
		cur, err := col.Find(ctx, filter, options.Find().SetSort(sortSpec).SetSkip(skip).SetLimit(limit))
		if err != nil {
			return nil, err
		}
		defer cur.Close(ctx)
		var docs []danmakuDoc
		if err := cur.All(ctx, &docs); err != nil {
			return nil, err
		}
		return docs, nil
	}
	docs, err := fetch(0)
	if err != nil {
		return nil, err
	}
	out := make([]api.Item, 0, len(docs))
	for _, d := range docs {
		if textMatch != nil && textMatch(d.Text) {
			continue
		}
		out = append(out, toAPIItem(d))
	}
	// Backfill at most 1 extra page when post-query text filtering removes items.
	if textMatch != nil && len(out) < int(limit) && int64(len(docs)) == limit {
		if extra, extraErr := fetch(limit); extraErr == nil {
			for _, d := range extra {
				if textMatch(d.Text) {
					continue
				}
				out = append(out, toAPIItem(d))
				if len(out) >= int(limit) {
					break
				}
			}
		}
	}
	return out, nil
}
