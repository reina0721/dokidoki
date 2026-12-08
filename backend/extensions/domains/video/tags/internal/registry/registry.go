// Package registry collects passive tags.content-sources@1 contributions during
// assembly and seals them into an immutable read-only registry for concurrent use.
package registry

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
)

// ContentSources collects passive tags.content-sources@1 contributions during assembly.
type ContentSources struct {
	sources map[string]content.TagContentSource
}

// NewContentSources constructs the passive receiver for slot tags.content-sources@1.
func NewContentSources() *ContentSources {
	return &ContentSources{
		sources: make(map[string]content.TagContentSource),
	}
}

// SourceKind returns the normalized unique contribution identity for slot tags.content-sources@1.
func (*ContentSources) SourceKind(src content.TagContentSource) string {
	return strings.ToLower(strings.TrimSpace(src.Kind))
}

// AddTagContentSource registers one passive cross-genre content source by kind.
func (c *ContentSources) AddTagContentSource(src content.TagContentSource) error {
	if c == nil {
		return errors.New("tag content sources receiver is nil")
	}
	kind := c.SourceKind(src)
	if kind == "" || src.ListByTagIDs == nil {
		return errors.New("tag content source requires non-empty kind and ListByTagIDs callback")
	}
	if _, exists := c.sources[kind]; exists {
		return errors.New("duplicate tag content source for kind " + kind)
	}
	src.Kind = kind
	c.sources[kind] = src
	return nil
}

// Seal produces an immutable snapshot safe for concurrent fan-out queries.
func (c *ContentSources) Seal() api.ContentRegistry {
	if c == nil || len(c.sources) == 0 {
		return &Registry{
			byKind: map[string]content.TagContentSource{},
			list:   []content.TagContentSource{},
		}
	}
	cloned := maps.Clone(c.sources)
	keys := slices.Sorted(maps.Keys(cloned))
	ordered := make([]content.TagContentSource, 0, len(keys))
	for _, k := range keys {
		ordered = append(ordered, cloned[k])
	}
	return &Registry{
		byKind: cloned,
		list:   ordered,
	}
}

// Registry is the immutable runtime registry of passive tag content sources.
type Registry struct {
	byKind map[string]content.TagContentSource
	list   []content.TagContentSource
}

// ListSources returns all registered content sources sorted deterministically by Kind.
func (r *Registry) ListSources() []content.TagContentSource {
	if r == nil || len(r.list) == 0 {
		return nil
	}
	return slices.Clone(r.list)
}

// Lookup returns the registered TagContentSource for kind, if present.
func (r *Registry) Lookup(kind string) (content.TagContentSource, bool) {
	if r == nil {
		return content.TagContentSource{}, false
	}
	src, ok := r.byKind[strings.ToLower(strings.TrimSpace(kind))]
	return src, ok
}
