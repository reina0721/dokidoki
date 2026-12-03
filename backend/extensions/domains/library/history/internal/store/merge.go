package store

import (
	"context"
	"encoding/json"
)

func (w Writer) MergeBrowsingHistory(ctx context.Context, uuid string, uid int64, category, id string, anchor *string, now int64) (json.RawMessage, error) {
	row, err := w.save(ctx, uuid, uid, category, id, anchor, true, now)
	if err != nil {
		return nil, err
	}
	return historicalJSON(row), nil
}

// Older records may contain extension fields. Their JSON encoding error belongs
// to the response writer, after any confirmed database update.
func historicalJSON(v any) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage{0xff}
	}
	return raw
}
