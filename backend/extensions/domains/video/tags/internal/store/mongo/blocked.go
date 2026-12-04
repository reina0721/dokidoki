package mongo

import (
	"context"
	"encoding/json"
	"errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Database interface{ Database() *mongo.Database }
type Documents interface {
	Documents(*mongo.Database, string, ...options.Lister[options.CollectionOptions]) *mongo.Collection
	AggregateRows(context.Context, *mongo.Collection, bson.A, ...options.Lister[options.AggregateOptions]) ([]map[string]any, error)
}
type BlockDocuments struct {
	DB        Database
	Documents Documents
}

func (s BlockDocuments) BlockTagDocuments(ctx context.Context, ids []int32) (map[int32][]json.RawMessage, error) {
	out := make(map[int32][]json.RawMessage)
	if len(ids) == 0 {
		return out, nil
	}
	c := s.Documents.Documents(s.DB.Database(), "video-tags")
	rows, err := s.Documents.AggregateRows(ctx, c, bson.A{bson.M{"$match": bson.M{"tagId": bson.M{"$in": ids}}}, bson.M{"$project": bson.M{"key": bson.M{"$toInt": "$tagId"}, "doc": "$$ROOT", "_id": 0}}})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		id, ok := row["key"].(int32)
		if !ok {
			return nil, errors.New("invalid tag identifier projection")
		}
		data, err := json.Marshal(row["doc"])
		if err != nil {
			return nil, err
		}
		out[id] = append(out[id], data)
	}
	return out, nil
}
func (s BlockDocuments) UnkeyedBlockTagDocuments(ctx context.Context) ([]json.RawMessage, error) {
	rows, err := s.Documents.AggregateRows(ctx, s.Documents.Documents(s.DB.Database(), "video-tags"), bson.A{bson.M{"$match": bson.M{"tagId": nil}}})
	if err != nil {
		return nil, err
	}
	var out []json.RawMessage
	for _, row := range rows {
		data, err := json.Marshal(row)
		if err != nil {
			return nil, err
		}
		out = append(out, data)
	}
	return out, nil
}
