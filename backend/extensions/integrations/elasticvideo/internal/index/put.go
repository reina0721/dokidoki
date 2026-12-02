package index

import (
	"context"
	"errors"
	"net/http"
	"strconv"
)

func (s *Index) Put(ctx context.Context, id int64, doc map[string]any) error {
	var result struct{ Result string }
	if err := s.request(ctx, http.MethodPut, "_doc/"+strconv.FormatInt(id, 10)+"?refresh=true", doc, &result); err != nil {
		return err
	}
	if result.Result != "created" && result.Result != "updated" && result.Result != "noop" {
		return errors.New("video indexing was not acknowledged")
	}
	return nil
}
