package store

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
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
func project(row map[string]any) api.Comment {
	return api.Comment{
		ID:            field(row, "_id"),
		Author:        field(row, "UUID"),
		Index:         field(row, "commentIndex"),
		Route:         field(row, "commentRoute"),
		Content:       field(row, "content"),
		DownvoteCount: field(row, "downvoteCount"),
		Edited:        field(row, "editDateTime"),
		Emitted:       field(row, "emitTime"),
		Blocked:       flag(row, "isBlockedByOther"),
		Downvoted:     flag(row, "isDownvote"),
		Upvoted:       flag(row, "isUpvote"),
		Children:      field(row, "subComments"),
		ChildCount:    field(row, "subCommentsCount"),
		Text:          field(row, "text"),
		UID:           field(row, "uid"),
		UpvoteCount:   field(row, "upvoteCount"),
		User:          field(row, "userInfo"),
		VideoID:       field(row, "videoId"),
	}
}

type Page struct {
	Legacy interface {
		Comments(ctx context.Context, id, page, size int64, uuid, token string) ([]map[string]any, int64, error)
	}
}

func (s Page) Page(ctx context.Context, id, page, size int64, uuid, token string) ([]api.Comment, int64, error) {
	rows, count, err := s.Legacy.Comments(ctx, id, page, size, uuid, token)
	if err != nil || rows == nil {
		return nil, count, err
	}
	result := make([]api.Comment, len(rows))
	for i, row := range rows {
		result[i] = project(row)
	}
	return result, count, nil
}
func (d Discussion) Publish(ctx context.Context, uuid string, uid int64, video float64, text string) (api.Comment, error) {
	row, err := d.CreateComment(ctx, uuid, uid, video, text)
	if err != nil {
		return api.Comment{}, err
	}
	return project(row), nil
}
