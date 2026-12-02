package persistence

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/playback"
	"time"
)

type Writer struct{ DB Database }

func (s Writer) InsertDanmaku(ctx context.Context, uuid string, uid int64, in playback.Input) error {
	_, err := s.DB.Database().Collection("danmakus").InsertOne(ctx, document{Message: Message(in), UUID: uuid, UID: uid, Edited: time.Now().UnixMilli()})
	return err
}
