package contributions

import (
	"context"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/api"
)

type stubStore struct {
	api.Store
	topics map[string]api.Topic
}

func (s stubStore) GetTopic(_ context.Context, ref string) (api.Topic, error) {
	if t, ok := s.topics[ref]; ok {
		return t, nil
	}
	lower := strings.ToLower(strings.Trim(strings.TrimSpace(ref), "#"))
	for _, t := range s.topics {
		if t.NormalizedName == lower {
			return t, nil
		}
	}
	return api.Topic{}, api.ErrTopicNotFound
}

func (s stubStore) SearchLocalTopics(_ context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
	kw := strings.ToLower(strings.TrimSpace(q.Keyword))
	var out []content.SearchItem
	for _, t := range s.topics {
		if t.Status != api.TopicStatusActive {
			continue
		}
		if kw != "" && !strings.Contains(strings.ToLower(t.Name+" "+t.Summary), kw) {
			continue
		}
		out = append(out, content.SearchItem{
			ID:          t.TopicID,
			Title:       t.Name,
			Snippet:     t.Summary,
			CoverURL:    t.Cover,
			Partition:   t.Category,
			PublishedAt: t.CreatedAt,
			Score:       t.HotScore,
		})
	}
	return out, nil
}

func TestTopicEmbedMetadataProvider(t *testing.T) {
	st := stubStore{
		topics: map[string]api.Topic{
			"topic-1": {
				TopicID:        "topic-1",
				Name:           "Summer Comiket",
				NormalizedName: "summer comiket",
				Summary:        "Highlights from Summer Comiket 2026.",
				Cover:          "topic-cover-1",
				Status:         api.TopicStatusActive,
				CreatedAt:      1700000000000,
			},
			"topic-archived": {
				TopicID:        "topic-archived",
				Name:           "Archived Event",
				NormalizedName: "archived event",
				Status:         api.TopicStatusArchived,
			},
		},
	}

	prov := NewTopicEmbedMetadataProvider(st)
	if prov.Kind != "topic" {
		t.Fatalf("Kind = %q, want topic", prov.Kind)
	}

	meta, ok, err := prov.Resolve(t.Context(), "topic-1")
	if err != nil || !ok {
		t.Fatalf("Resolve(topic-1): ok=%v err=%v", ok, err)
	}
	if meta.Title != "#Summer Comiket#" || meta.CanonicalPath != "/topics/topic-1" || meta.ThumbnailURL != "topic-cover-1" || meta.OEmbedType != "link" {
		t.Fatalf("unexpected embed metadata: %+v", meta)
	}

	// Normalized name lookup works too.
	metaByName, ok, err := prov.Resolve(t.Context(), "summer comiket")
	if err != nil || !ok || metaByName.ID != "topic-1" {
		t.Fatalf("Resolve by normalizedName failed: meta=%+v ok=%v err=%v", metaByName, ok, err)
	}

	// Archived or missing topics resolve as unavailable.
	if _, ok, err := prov.Resolve(t.Context(), "topic-archived"); err != nil || ok {
		t.Fatalf("archived topic should not resolve: ok=%v err=%v", ok, err)
	}
	if _, ok, err := prov.Resolve(t.Context(), "missing"); err != nil || ok {
		t.Fatalf("missing topic should not resolve: ok=%v err=%v", ok, err)
	}
}

func TestTopicSearchSource(t *testing.T) {
	st := stubStore{
		topics: map[string]api.Topic{
			"topic-1": {
				TopicID:        "topic-1",
				Name:           "DokiDoki Live",
				NormalizedName: "dokidoki live",
				Summary:        "Annual music showcase",
				Category:       "music",
				Status:         api.TopicStatusActive,
				HotScore:       42.5,
			},
			"topic-2": {
				TopicID:        "topic-2",
				Name:           "Hidden Archived",
				NormalizedName: "hidden archived",
				Status:         api.TopicStatusArchived,
			},
		},
	}

	src := NewSearchSource(st)
	if src.Kind != "topic" {
		t.Fatalf("Kind = %q, want topic", src.Kind)
	}
	items, err := src.SearchLocal(t.Context(), content.SearchFallbackQuery{Keyword: "music"})
	if err != nil {
		t.Fatalf("SearchLocal: %v", err)
	}
	if len(items) != 1 || items[0].Kind != "topic" || items[0].ID != "topic-1" {
		t.Fatalf("unexpected search items: %+v", items)
	}
}
