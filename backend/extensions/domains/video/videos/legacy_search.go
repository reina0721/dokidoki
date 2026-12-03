package videos

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/read"
)

// SearchIndex and IndexWriter retain the pre-existing Go registration signatures.
type SearchIndex interface {
	Enabled() bool
	Search(context.Context, string) ([]int64, error)
}
type IndexWriter interface {
	Enabled() bool
	Put(context.Context, int64, map[string]any) error
	Delete(context.Context, int64) error
}

type embeddedSearch struct{ SearchIndex }

func legacySearch(old SearchIndex) read.SearchIndex {
	if old == nil {
		return nil
	}
	return embeddedSearch{old}
}
func (s embeddedSearch) Candidates(ctx context.Context, q read.KeywordQuery) (read.Candidates, error) {
	ids, err := s.Search(ctx, q.Keyword)
	return read.Candidates{IDs: ids}, err
}

type embeddedIndex struct{ IndexWriter }

func legacyProjection(old IndexWriter) publication.Index {
	if old == nil {
		return nil
	}
	return embeddedIndex{old}
}

// Only the old embedding API receives the historical document field names.
func (s embeddedIndex) Publish(ctx context.Context, p publication.Projection) error {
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
	return s.Put(ctx, p.VideoID, doc)
}
