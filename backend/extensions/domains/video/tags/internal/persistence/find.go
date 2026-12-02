package persistence

import (
	"context"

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
	DB Database
	Tx transaction.Transactor
}

type BlockProjection struct{}

func (BlockProjection) BlockTagLookup() bson.M {
	return bson.M{"$lookup": bson.M{"from": "video-tags", "localField": "tagIdInt", "foreignField": "tagId", "as": "item"}}
}

func (s Store) Search(ctx context.Context, pattern string) ([]api.TagSnapshot, error) {
	return s.find(ctx, bson.M{"tagNameList.tagName.name": bson.M{"$regex": pattern, "$options": "i"}})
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
