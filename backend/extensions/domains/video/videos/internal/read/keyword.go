package read

import (
	"context"
)

func (v Service) Search(ctx context.Context, keyword string) Page {
	if keyword == "" {
		return Page{State: SearchEmpty}
	}
	if v.SearchIndex == nil || !v.SearchIndex.Enabled() {
		return Page{State: IndexUnavailable}
	}
	ids, err := v.SearchIndex.Search(ctx, keyword)
	if err != nil {
		return Page{State: IndexFailed, Err: err}
	}
	if len(ids) == 0 {
		return Page{State: NoMatches}
	}
	rows, err := v.Store.ByKeywords(ctx, ids)
	if err != nil {
		return Page{State: MatchingVideosFailed, Err: err}
	}
	if len(rows) == 0 {
		return Page{State: NoPublicMatches}
	}
	return Page{State: MatchesLoaded, Rows: rows}
}
