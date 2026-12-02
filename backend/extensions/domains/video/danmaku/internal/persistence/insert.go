package persistence

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/playback"
)

type Writer struct {
	DB    Database
	Clock clock.Source
}

func (s Writer) InsertDanmaku(ctx context.Context, uuid string, uid int64, in playback.Input) error {
	_, err := s.DB.Database().Collection("danmakus").InsertOne(ctx, document{Message: Message(in), UUID: uuid, UID: uid, Edited: clock.Now(s.Clock).UnixMilli()})
	return err
}
