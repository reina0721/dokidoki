// Package api defines the cross-genre user-space work lookup and provider registry contracts.
package api

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

// WorkLookup resolves a single work across registered space.works@1 providers
// for features such as pinned profile works without introducing a cycle with profiles.
type WorkLookup interface {
	ResolveWork(ctx context.Context, viewerAccountID, kind, id string) (content.WorkSummary, bool, error)
}

// ProviderRegistry exposes sealed space.works@1 providers to domains.space.http.
type ProviderRegistry interface {
	Get(kind string) (content.SpaceProvider, bool)
	All() []content.SpaceProvider
	Kinds() []string
}

// EmbedLookup resolves polymorphic internal content references across registered content.embed-resolvers@1 providers.
type EmbedLookup interface {
	BatchResolveEmbeds(ctx context.Context, viewerAccountID string, refs []content.EmbedRef) (map[string]content.EmbedCard, error)
}
