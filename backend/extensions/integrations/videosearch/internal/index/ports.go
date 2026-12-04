package index

import (
	"context"
	search "github.com/reina0721/dokidoki/backend/contracts/infra/videosearch"
)

type Candidates struct{ Source *Index }

func (r Candidates) Enabled() bool { return r.Source.Enabled() }
func (r Candidates) Candidates(ctx context.Context, q search.Query) (search.Candidates, error) {
	ids, err := r.Source.Search(ctx, q.Keyword)
	return search.Candidates{IDs: ids}, err
}

type Publisher struct{ Source *Index }

func (w Publisher) Enabled() bool                              { return w.Source.Enabled() }
func (w Publisher) Delete(ctx context.Context, id int64) error { return w.Source.Delete(ctx, id) }
func (w Publisher) Publish(ctx context.Context, p search.Projection) error {
	doc := map[string]any{"kvid": p.VideoID}
	if p.Title != nil {
		doc["title"] = p.Title
	}
	if p.Description != nil {
		doc["description"] = p.Description
	}
	if p.Category != nil {
		doc["videoCategory"] = p.Category
	}
	if p.Tags != nil {
		doc["videoTagList"] = p.Tags
	}
	return w.Source.Put(ctx, p.VideoID, doc)
}
