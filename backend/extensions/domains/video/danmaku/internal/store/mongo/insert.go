package persistence

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/playback"
)

type Writer struct {
	DB Database
}

func (s Writer) InsertDanmaku(ctx context.Context, uuid string, uid int64, in playback.Input) error {
	_, err := s.DB.Database().Collection("danmakus").InsertOne(ctx, document{Message: Message{VideoID: in.VideoID, Time: in.Time, Text: in.Text, Color: in.Color, FontSize: in.FontSize, Mode: in.Mode, Rainbow: in.Rainbow}, UUID: uuid, UID: uid, Edited: in.Edited})
	return err
}
