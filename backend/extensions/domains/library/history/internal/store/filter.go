package store

import (
	"context"
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type Filter struct {
	conn     dbconn.Connection
	observer telemetry.Observer
}

func NewFilter(conn dbconn.Connection, observer telemetry.Observer) Filter {
	return Filter{conn, observer}
}
func (f Filter) FilterBrowsingHistory(ctx context.Context, uid int64, title string) (cards []api.Card, err error) {
	if f.observer != nil {
		start := time.Now()
		defer func() { telemetry.RecordQueryWork(ctx, f.observer, start, err) }()
	}
	fields := bson.M{"uid": 1, "category": 1, "anchor": 1, "lastUpdateDateTime": 1}
	fields["id"] = "$id_number"
	for _, name := range []string{"videoId", "title", "image", "uploadDate", "watchedCount", "duration", "description"} {
		fields[name] = "$video." + name
	}
	fields["uploader"] = "$author.username"
	fields["uploaderId"] = "$author.uid"
	video := bson.M{"$lookup": bson.M{"from": "videos", "localField": "id_number", "foreignField": "videoId", "as": "video"}}
	author := bson.M{"$lookup": bson.M{"from": "user-infos", "localField": "video.uploaderId", "foreignField": "uid", "as": "author"}}
	pipeline := bson.A{
		bson.M{"$match": bson.M{"uid": uid, "category": "video"}},
		bson.M{"$set": bson.M{"id_number": bson.M{"$toInt": "$id"}}},
		video,
		bson.M{"$unwind": "$video"},
		bson.M{"$match": bson.M{"video.title": bson.M{"$regex": title, "$options": "i"}}},
		author,
		bson.M{"$unwind": "$author"}, bson.M{"$sort": bson.M{"lastUpdateDateTime": -1}}, bson.M{"$project": fields},
	}
	db, err := database(f.conn)
	if err != nil {
		return nil, err
	}
	docs := dbconn.Adapters{}
	rows, err := docs.AggregateRows(ctx, docs.Documents(db, "browsing-histories"), pipeline, docs.SimpleCollation())
	if err != nil {
		return nil, err
	}
	cards = make([]api.Card, 0, len(rows))
	for _, r := range rows {
		field := func(key string) json.RawMessage {
			v, ok := r[key]
			if !ok {
				return nil
			}
			return historicalJSON(v)
		}
		cards = append(cards, api.Card{ObjectID: field("_id"), Anchor: field("anchor"), Category: field("category"), Description: field("description"), Duration: field("duration"), ID: field("id"), Image: field("image"), LastUpdated: field("lastUpdateDateTime"), Title: field("title"), UID: field("uid"), UploadDate: field("uploadDate"), Uploader: field("uploader"), UploaderID: field("uploaderId"), VideoID: field("videoId"), Watched: field("watchedCount")})
	}
	return cards, nil
}
