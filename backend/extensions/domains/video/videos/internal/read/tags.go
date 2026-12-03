package read

import (
	"context"
)

func (v Service) Tags(ctx context.Context, ids []float64) Page {
	if len(ids) == 0 {
		return Page{State: TagIDsMissing}
	}
	rows, err := v.Store.ByTags(ctx, ids)
	if err != nil {
		return Page{State: TagReadFailed, Err: err}
	}
	return Page{State: TagsLoaded, Rows: rows}
}
