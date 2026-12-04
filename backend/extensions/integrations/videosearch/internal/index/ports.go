package index

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/api"
)

func (s *Index) CandidateReader() api.CandidateReader   { return candidateView{s} }
func (s *Index) ProjectionWriter() api.ProjectionWriter { return projectionView{s} }

type candidateView struct{ reader *Index }

func (v candidateView) Enabled() bool { return v.reader.Enabled() }
func (v candidateView) Candidates(ctx context.Context, in api.Query) (api.Candidates, error) {
	ids, err := v.reader.Search(ctx, in.Keyword)
	return api.Candidates{IDs: ids}, err
}

type projectionView struct{ writer *Index }

func (v projectionView) Enabled() bool                              { return v.writer.Enabled() }
func (v projectionView) Delete(ctx context.Context, id int64) error { return v.writer.Delete(ctx, id) }
func (v projectionView) Publish(ctx context.Context, p api.Projection) error {
	doc := map[string]any{"videoId": p.VideoID}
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
	return v.writer.Put(ctx, p.VideoID, doc)
}
