package api

import (
	"context"
	"encoding/json"
)

type Card = struct {
	ID, Description, Duration, EditedAt, Image, Title                         json.Marshaler
	UploadedAt, Uploader, UploaderID, UploaderNickname, VideoID, WatchedCount json.Marshaler
}
type ContentPage = struct {
	Count int64
	Cards []Card
}
type Reader interface {
	Page(context.Context, []string, int64, int64) (ContentPage, error)
}
