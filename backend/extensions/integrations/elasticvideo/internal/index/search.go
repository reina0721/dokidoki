package index

import (
	"context"
	"errors"
	"net/http"
)

func (s *Index) Search(ctx context.Context, keyword string) ([]int64, error) {
	var response struct {
		TimedOut bool `json:"timed_out"`
		Hits     *struct {
			Hits []struct {
				Source struct {
					ID *int64 `json:"kvid"`
				} `json:"_source"`
			} `json:"hits"`
		} `json:"hits"`
	}
	query := map[string]any{"query": map[string]any{"query_string": map[string]string{"query": keyword}}, "_source": []string{"kvid"}}
	if err := s.request(ctx, http.MethodPost, "_search", query, &response); err != nil {
		return nil, err
	}
	if response.TimedOut || response.Hits == nil {
		return nil, errors.New("incomplete video search")
	}
	ids := make([]int64, 0, len(response.Hits.Hits))
	seen := map[int64]bool{}
	for _, hit := range response.Hits.Hits {
		if id := hit.Source.ID; id != nil && !seen[*id] {
			ids = append(ids, *id)
			seen[*id] = true
		}
	}
	return ids, nil
}
