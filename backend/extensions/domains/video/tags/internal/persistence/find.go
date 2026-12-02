package persistence

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Database interface {
	Database() *mongo.Database
}

type Store struct {
	Sequence      Sequence
	Clock         clock.Source
	Observer      telemetry.Observer
	SearchTimeout time.Duration
	DB            Database
	Tx            transaction.Transactor
}

type BlockProjection struct{}

func (BlockProjection) BlockTagLookup() bson.M {
	return bson.M{"$lookup": bson.M{"from": "video-tags", "localField": "tagIdInt", "foreignField": "tagId", "as": "item"}}
}

func (s Store) Search(ctx context.Context, pattern string) (rows []api.TagSnapshot, err error) {
	if s.SearchTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.SearchTimeout)
		defer cancel()
	}
	if s.Observer != nil {
		start := time.Now()
		defer func() { telemetry.RecordQueryWork(ctx, s.Observer, start, err) }()
	}
	filter := bson.M{"tagNameList.tagName.name": bson.M{"$regex": pattern, "$options": "i"}}
	if s.SearchTimeout <= 0 {
		return s.find(ctx, filter)
	}
	// A completed cursor can race the context timer callback. The explicitly
	// configured budget uses the same monotonic deadline at both boundaries.
	deadline, _ := ctx.Deadline()
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if !time.Now().Before(deadline) {
		return nil, context.DeadlineExceeded
	}
	rows, err = s.find(ctx, filter)
	if err == nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err == nil && !time.Now().Before(deadline) {
		return nil, context.DeadlineExceeded
	}
	return rows, err
}

func (s Store) ByIDs(ctx context.Context, ids []float64) ([]api.TagSnapshot, error) {
	return s.find(ctx, bson.M{"tagId": bson.M{"$in": ids}})
}

func (s Store) find(ctx context.Context, filter bson.M) ([]api.TagSnapshot, error) {
	cur, err := s.DB.Database().Collection("video-tags").Find(ctx, filter, options.Find().SetProjection(bson.M{"tagId": 1, "tagNameList": 1}))
	if err != nil {
		return nil, err
	}
	var rows []Document
	if err := cur.All(ctx, &rows); err != nil {
		return nil, err
	}
	tags := make([]api.TagSnapshot, 0, len(rows))
	for _, row := range rows {
		tags = append(tags, row.view())
	}
	return tags, nil
}
