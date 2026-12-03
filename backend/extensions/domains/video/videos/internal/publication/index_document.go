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
	return s.Index.Publish(ctx, Projection{VideoID: id, Title: doc.Title, Description: doc.Description, Category: doc.Category, Tags: doc.Tags})
}

type Projection = struct {
	VideoID                            int64
	Title, Description, Category, Tags json.RawMessage
}
