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
	candidates, err := v.SearchIndex.Candidates(ctx, KeywordQuery{Keyword: keyword})
	if err != nil {
		return Page{State: IndexFailed, Err: err}
	}
	if len(candidates.IDs) == 0 {
		return Page{State: NoMatches}
	}
	rows, err := v.Store.ByKeywords(ctx, candidates.IDs)
	if err != nil {
		return Page{State: MatchingVideosFailed, Err: err}
	}
	if len(rows) == 0 {
		return Page{State: NoPublicMatches}
	}
	return Page{State: MatchesLoaded, Rows: rows}
}
