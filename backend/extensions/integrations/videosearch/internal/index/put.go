package index

import (
	"context"
	"errors"
	"net/http"
	"strconv"
)

func (s *Index) Put(ctx context.Context, id int64, doc map[string]any) error {
	var result struct{ Result string }
	return s.request(ctx, http.MethodPut, "_doc/"+strconv.FormatInt(id, 10)+"?refresh=true", doc, &result, func() error {
		if result.Result != "created" && result.Result != "updated" && result.Result != "noop" {
			return errors.New("video indexing was not acknowledged")
		}
		return nil
	})
}
