package store

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
)

func field(row map[string]any, key string) json.RawMessage {
	v, ok := row[key]
	if !ok {
		return nil
	}
	result, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage{0xff}
	}
	return result
}
func flag(row map[string]any, key string) *bool {
	v, ok := row[key].(bool)
	if !ok {
		return nil
	}
	return &v
}
func project(row map[string]any) api.Message {
	return api.Message{
		ID:       field(row, "_id"),
		Author:   field(row, "UUID"),
		Color:    field(row, "color"),
		Edited:   field(row, "editDateTime"),
		Rainbow:  field(row, "enableRainbow"),
		FontSize: field(row, "fontSize"),
		Blocked:  flag(row, "isBlockedByOther"),
		Mode:     field(row, "mode"),
		Text:     field(row, "text"),
		Time:     field(row, "time"),
		UID:      field(row, "uid"),
		UUID:     field(row, "uuid"),
		VideoID:  field(row, "videoId"),
	}
}

type Page struct {
	Legacy interface {
		Danmaku(ctx context.Context, id, uid int64, hint string) ([]map[string]any, error)
	}
}

func (s Page) Page(ctx context.Context, id, uid int64, hint string) ([]api.Message, error) {
	rows, err := s.Legacy.Danmaku(ctx, id, uid, hint)
	if err != nil || rows == nil {
		return nil, err
	}
	result := make([]api.Message, len(rows))
	for i, row := range rows {
		result[i] = project(row)
	}
	return result, nil
}
