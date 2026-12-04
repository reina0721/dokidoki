package projection

import (
	"context"
	"encoding/json"
	"errors"
	"math"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/content"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type reader struct{ Database dbconn.Connection }

func New(db dbconn.Connection) content.Reader { return reader{Database: db} }

func offset(page, size int64) (int64, error) {
	if page <= 0 || size <= 0 || page-1 > math.MaxInt64/size {
		return 0, errors.New("invalid feed page")
	}
	return (page - 1) * size, nil
}

// Each selected value can be absent, explicitly null or a historical BSON value.
func optional(doc map[string]any, key string) json.Marshaler {
	value, present := doc[key]
	if !present {
		return nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return invalidValue{err}
	}
	return json.RawMessage(raw)
}

type invalidValue struct{ cause error }

func (v invalidValue) MarshalJSON() ([]byte, error) { return nil, v.cause }

func (r reader) Page(ctx context.Context, authors []string, page, size int64) (content.ContentPage, error) {
	skip, err := offset(page, size)
	if err != nil {
		return content.ContentPage{}, err
	}
	fields := bson.M{"videoId": 1, "title": 1, "image": 1, "uploadDate": 1, "watchedCount": 1, "uploaderId": 1, "duration": 1, "description": 1, "editDateTime": 1, "uploader": "$profile.username", "uploaderNickname": "$profile.userNickname"}
	// Count before dropping missing authors. Page boundaries precede unwind and the per-page sort.
	rows := bson.A{bson.M{"$lookup": bson.M{"from": "user-infos", "localField": "uploaderUUID", "foreignField": "UUID", "as": "profile"}}, bson.M{"$skip": skip}, bson.M{"$limit": size}, bson.M{"$unwind": "$profile"}, bson.M{"$sort": bson.M{"uploadDate": -1}}, bson.M{"$project": fields}}
	pipe := mongo.Pipeline{
		bson.D{{Key: "$match", Value: bson.M{"uploaderUUID": bson.M{"$in": authors}, "pendingReview": false}}},
		bson.D{{Key: "$facet", Value: bson.M{"count": bson.A{bson.M{"$count": "n"}}, "rows": rows}}},
	}
	videos := dbconn.Database(r.Database).Collection("videos", options.Collection().SetReadPreference(readpref.Primary()))
	cur, err := videos.Aggregate(ctx, pipe)
	if err != nil {
		return content.ContentPage{}, err
	}
	defer cur.Close(ctx)
	if !cur.Next(ctx) {
		if err := cur.Err(); err != nil {
			return content.ContentPage{}, err
		}
		return content.ContentPage{}, mongo.ErrNoDocuments
	}
	var records struct {
		Count []struct{ N int64 }
		Rows  []map[string]any
	}
	if err := cur.Decode(&records); err != nil {
		return content.ContentPage{}, err
	}
	result := content.ContentPage{Cards: make([]content.Card, 0, len(records.Rows))}
	if len(records.Count) > 0 {
		result.Count = records.Count[0].N
	}
	for _, row := range records.Rows {
		result.Cards = append(result.Cards, content.Card{
			ID: optional(row, "_id"), Description: optional(row, "description"), Duration: optional(row, "duration"), EditedAt: optional(row, "editDateTime"), Image: optional(row, "image"), Title: optional(row, "title"),
			UploadedAt: optional(row, "uploadDate"), Uploader: optional(row, "uploader"), UploaderID: optional(row, "uploaderId"), UploaderNickname: optional(row, "uploaderNickname"), VideoID: optional(row, "videoId"), WatchedCount: optional(row, "watchedCount"),
		})
	}
	return result, nil
}
