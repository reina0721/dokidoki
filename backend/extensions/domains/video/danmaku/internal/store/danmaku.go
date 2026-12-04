package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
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
}

type BlockRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

type DanmakuStore struct {
	DB        dbconn.Connection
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

func (s *DanmakuStore) col() (*mongo.Collection, error) {
	db := dbconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("danmaku database unavailable")
	}
	return db.Collection("danmakus"), nil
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

func (s *DanmakuStore) List(ctx context.Context, q api.RangeQuery) ([]api.Item, error) {
	v, err := s.resolveVideo(ctx, q.VideoRef)
	if err != nil {
		return nil, err
	}
	col, err := s.col()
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
	}
	limit := int64(q.Limit)
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "timeSeconds", Value: 1}, {Key: "createdAt", Value: 1}}).
		SetLimit(limit))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var docs []danmakuDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.Item, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIItem(d))
	}
	return out, nil
}
