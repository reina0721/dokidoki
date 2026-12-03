package api

import (
	"context"
	"encoding/json"
)

// Message names the exact visible fields. An absent legacy value and an explicit
// null are distinct; original integral precision is retained in historical fields.
type Message struct {
	ID       json.RawMessage
	Author   json.RawMessage
	Color    json.RawMessage
	Edited   json.RawMessage
	Rainbow  json.RawMessage
	FontSize json.RawMessage
	Blocked  *bool
	Mode     json.RawMessage
	Text     json.RawMessage
	Time     json.RawMessage
	UID      json.RawMessage
	UUID     json.RawMessage
	VideoID  json.RawMessage
}
type PageReader interface {
	Page(ctx context.Context, id, uid int64, hint string) ([]Message, error)
}
