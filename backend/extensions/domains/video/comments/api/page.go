package api

import (
	"context"
	"encoding/json"
)

// Comment names the exact visible fields. An absent legacy value and an explicit
// null are distinct; original integral precision is retained in historical fields.
type Comment struct {
	ID            json.RawMessage
	Author        json.RawMessage
	Index         json.RawMessage
	Route         json.RawMessage
	Content       json.RawMessage
	DownvoteCount json.RawMessage
	Edited        json.RawMessage
	Emitted       json.RawMessage
	Blocked       *bool
	Downvoted     *bool
	Upvoted       *bool
	Children      json.RawMessage
	ChildCount    json.RawMessage
	Text          json.RawMessage
	UID           json.RawMessage
	UpvoteCount   json.RawMessage
	User          json.RawMessage
	VideoID       json.RawMessage
}
type PageReader interface {
	Page(ctx context.Context, id, page, size int64, uuid, token string) ([]Comment, int64, error)
}
