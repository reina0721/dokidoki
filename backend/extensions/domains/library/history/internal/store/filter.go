package store

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"go.mongodb.org/mongo-driver/v2/bson"
	"time"
)

type Profiles interface {
	LookupByUID(localField, alias string) bson.M
}
type Videos interface{ HistoryLookup() bson.M }
type Filter struct {
	Observer telemetry.Observer
	Database Database
	Docs     Documents
	Profiles Profiles
	Videos   Videos
}

func (f Filter) FilterBrowsingHistory(ctx context.Context, uid int64, title string) (rows []map[string]any, err error) {
	if f.Observer != nil {
		start := time.Now()
		defer func() { telemetry.RecordQueryWork(ctx, f.Observer, start, err) }()
	}
	fields := bson.M{"uid": 1, "category": 1, "anchor": 1, "lastUpdateDateTime": 1}
	fields["id"] = "$id_number"
	for _, name := range []string{"videoId", "title", "image", "uploadDate", "watchedCount", "duration", "description"} {
		fields[name] = "$video." + name
	}
	fields["uploader"] = "$author.username"
	fields["uploaderId"] = "$author.uid"
	pipeline := bson.A{
		bson.M{"$match": bson.M{"uid": uid, "category": "video"}},
		bson.M{"$set": bson.M{"id_number": bson.M{"$toInt": "$id"}}},
		f.Videos.HistoryLookup(),
		bson.M{"$unwind": "$video"},
		bson.M{"$match": bson.M{"video.title": bson.M{"$regex": title, "$options": "i"}}},
		f.Profiles.LookupByUID("video.uploaderId", "author"),
		bson.M{"$unwind": "$author"}, bson.M{"$sort": bson.M{"lastUpdateDateTime": -1}}, bson.M{"$project": fields},
	}
	return f.Docs.AggregateRows(ctx, f.Docs.Documents(f.Database.Database(), "browsing-histories"), pipeline, f.Docs.SimpleCollation())
}
