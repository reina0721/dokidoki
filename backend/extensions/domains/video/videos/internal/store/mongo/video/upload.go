package persistence

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
)

type Writer struct{ DB Database }

func (w Writer) AllocateVideoNumber(ctx context.Context) (int64, error) {
	return (VideoIDs{DB: w.DB}).AllocateVideoID(ctx)
}
func (w Writer) InsertSubmission(ctx context.Context, id, uid int64, uuid string, in api.Submission) error {
	doc, err := uploadDocument(in)
	if err != nil {
		return err
	}
	doc["videoId"], doc["uploaderId"], doc["uploaderUUID"] = id, uid, uuid
	_, err = w.DB.Database().Collection("videos").InsertOne(ctx, doc)
	return err
}
