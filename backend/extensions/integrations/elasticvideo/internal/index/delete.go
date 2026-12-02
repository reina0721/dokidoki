package index

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

func (s *Index) Delete(ctx context.Context, id int64) error {
	// Earlier documents can have a generated Elasticsearch _id. The stored kvid identifies them all.
	var result struct {
		Deleted  *int64
		TimedOut bool `json:"timed_out"`
		Failures []json.RawMessage
	}
	query := map[string]any{"query": map[string]any{"term": map[string]int64{"kvid": id}}}
	if err := s.request(ctx, http.MethodPost, "_delete_by_query?refresh=true", query, &result); err != nil {
		return err
	}
	if result.Deleted == nil || result.TimedOut || len(result.Failures) != 0 {
		return errors.New("video removal from search was incomplete")
	}
	return nil
}
