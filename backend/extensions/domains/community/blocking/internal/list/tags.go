package list

import (
	"context"
	"encoding/json"
)

type TagDocuments interface {
	UnkeyedBlockTagDocuments(context.Context) ([]json.RawMessage, error)
	BlockTagDocuments(context.Context, []int32) (map[int32][]json.RawMessage, error)
}

// Tags are expanded after the block window. A missing match keeps the original row.
func EnrichTags(ctx context.Context, tags TagDocuments, rows []Entry, keys []*int32) ([]Entry, error) {
	if len(rows) == 0 {
		return rows, nil
	}
	missing := false
	requested := make([]int32, 0, len(keys))
	for _, k := range keys {
		if k != nil {
			requested = append(requested, *k)
		} else {
			missing = true
		}
	}
	docs, err := tags.BlockTagDocuments(ctx, requested)
	if err != nil {
		return nil, err
	}
	var unkeyed []json.RawMessage
	if missing {
		unkeyed, err = tags.UnkeyedBlockTagDocuments(ctx)
		if err != nil {
			return nil, err
		}
	}
	out := make([]Entry, 0, len(rows))
	for i, row := range rows {
		found := unkeyed
		if keys[i] != nil {
			found = docs[*keys[i]]
		}
		if len(found) == 0 {
			out = append(out, row)
			continue
		}
		for _, doc := range found {
			row.Tag = doc
			out = append(out, row)
		}
	}
	return out, nil
}
