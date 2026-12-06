// Package contributions implements cross-leaf passive contribution adapters for
// domains.topics: embed.metadata@1 ("topic") and search.sources@1 ("topic").
package contributions

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/api"
)

func summarize(body string, maxRunes int) string {
	trimmed := strings.TrimSpace(body)
	runes := []rune(trimmed)
	if len(runes) <= maxRunes {
		return trimmed
	}
	return string(runes[:maxRunes])
}

// NewTopicEmbedMetadataProvider builds the embed.metadata@1 provider for Kind "topic".
func NewTopicEmbedMetadataProvider(st api.Store) content.EmbedMetadataProvider {
	return content.EmbedMetadataProvider{
		Kind: "topic",
		Resolve: func(ctx context.Context, ref string) (content.EmbedMetadata, bool, error) {
			if st == nil {
				return content.EmbedMetadata{}, false, nil
			}
			topicRef := strings.TrimSpace(ref)
			if topicRef == "" {
				return content.EmbedMetadata{}, false, nil
			}
			topic, err := st.GetTopic(ctx, topicRef)
			if errors.Is(err, api.ErrTopicNotFound) {
				return content.EmbedMetadata{}, false, nil
			}
			if err != nil {
				return content.EmbedMetadata{}, false, err
			}
			if topic.Status != api.TopicStatusActive {
				return content.EmbedMetadata{}, false, nil
			}
			return content.EmbedMetadata{
				Kind:          "topic",
				ID:            topic.TopicID,
				CanonicalPath: "/topics/" + topic.TopicID,
				Title:         "#" + topic.Name + "#",
				Description:   summarize(topic.Summary, 200),
				ThumbnailURL:  topic.Cover,
				OEmbedType:    "link",
				PublishedAt:   topic.CreatedAt,
			}, true, nil
		},
	}
}

// NewSearchSource builds the search.sources@1 contributor for Kind "topic".
func NewSearchSource(st api.Store) content.SearchSource {
	return content.SearchSource{
		Kind: "topic",
		SearchLocal: func(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
			if st == nil {
				return []content.SearchItem{}, nil
			}
			items, err := st.SearchLocalTopics(ctx, q)
			if err != nil {
				return nil, err
			}
			for i := range items {
				items[i].Kind = "topic"
			}
			return items, nil
		},
	}
}
