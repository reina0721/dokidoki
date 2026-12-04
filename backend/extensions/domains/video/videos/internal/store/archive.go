package store

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

func (w Writer) Archive(tx context.Context, video LockedVideo, uid int64, actor string, now func() time.Time) error {
	uploader, ok := video.Row["uploaderUUID"].(string)
	if !ok || uploader == "" {
		return api.ErrNotFound
	}
	err := w.Profiles.CheckUploader(tx, uploader)
	if fault.Is(err, mongo.ErrNoDocuments) {
		return api.ErrNotFound
	}
	if err != nil {
		return err
	}
	video.Row["_operatorUid_"], video.Row["_operatorUUID_"], video.Row["editDateTime"] = uid, actor, now().UnixMilli()
	if _, err := dbconn.Database(w.DB).Collection("removed-videos").InsertOne(tx, video.Row); err != nil {
		// Only duplicate archives map to the public business failure. Driver transaction labels must survive.
		if mongo.IsDuplicateKeyError(err) {
			return publication.ErrArchive
		}
		return err
	}
	res, err := video.collection.DeleteOne(tx, video.selector)
	if err != nil {
		return err
	}
	if res.DeletedCount != 1 {
		return api.ErrNotFound
	}
	return nil
}
