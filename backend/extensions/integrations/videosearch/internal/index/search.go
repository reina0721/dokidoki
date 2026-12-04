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
					ID *int64 `json:"videoId"`
				} `json:"_source"`
			} `json:"hits"`
		} `json:"hits"`
	}
	query := map[string]any{
		"query": map[string]any{
			"simple_query_string": map[string]any{
				"query":            keyword,
				"fields":           []string{"title^3", "videoTagList^2", "description"},
				"default_operator": "and",
			},
		},
		"_source": []string{"videoId"},
		"size":    200,
	}
	err := s.request(ctx, http.MethodPost, "_search", query, &response, func() error {
		if response.TimedOut || response.Hits == nil {
			return errors.New("incomplete video search")
		}
		return nil
	})
	if err != nil {
		return nil, err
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
