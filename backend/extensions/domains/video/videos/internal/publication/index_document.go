package publication

import (
	"context"
	"encoding/json"
)

func (s Service) syncIndex(ctx context.Context, id int64, doc IndexSource, publish bool) error {
	if !publish {
		return s.Index.Delete(ctx, id)
	}
	if doc.EncodingError != nil {
		return doc.EncodingError
	}
	fields := map[string]any{"kvid": id}
	for _, f := range []struct {
		name  string
		value json.RawMessage
	}{{"title", doc.Title}, {"description", doc.Description}, {"videoCategory", doc.Category}, {"videoTagList", doc.Tags}} {
		if f.value != nil {
			fields[f.name] = f.value
		}
	}
	return s.Index.Put(ctx, id, fields)
}
