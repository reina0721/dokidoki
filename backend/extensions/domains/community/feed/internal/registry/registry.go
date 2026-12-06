// Package registry collects passive feed.sources@1 contributions during assembly
// and seals them into an immutable read-only source table.
package registry

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/api"
)

// Sources collects passive feed.sources@1 contributions before binding seals them.
type Sources struct {
	mu     sync.Mutex
	sealed bool
	byKind map[string]content.FeedSource
}

// NewSources constructs an empty passive contribution receiver for feed.sources@1.
func NewSources() *Sources {
	return &Sources{}
}

// Kind returns the stable contribution identity required by slot feed.sources@1.
func (*Sources) Kind(spec content.FeedSource) string {
	if normalized, ok := api.NormalizeKind(spec.Kind); ok && normalized != api.KindAll {
		return normalized
	}
	return strings.ToLower(strings.TrimSpace(spec.Kind))
}

// AddFeedSource validates and registers one cross-genre feed source before sealing.
func (s *Sources) AddFeedSource(spec content.FeedSource) error {
	if s == nil {
		return errors.New("nil feed source receiver")
	}
	kind := s.Kind(spec)
	if kind == "" {
		return errors.New("feed source requires a non-empty kind")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sealed {
		return errors.New("feed source receiver is already sealed")
	}
	if s.byKind == nil {
		s.byKind = make(map[string]content.FeedSource)
	}
	if _, dup := s.byKind[kind]; dup {
		return errors.New("duplicate feed source kind")
	}
	spec.Kind = kind
	s.byKind[kind] = spec
	return nil
}

// Seal freezes collected contributions into an immutable Registry.
func (s *Sources) Seal() *Registry {
	if s == nil {
		return &Registry{byKind: map[string]content.FeedSource{}}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sealed = true
	kinds := slices.Sorted(maps.Keys(s.byKind))
	byKind := make(map[string]content.FeedSource, len(kinds))
	ordered := make([]content.FeedSource, 0, len(kinds))
	for _, k := range kinds {
		src := s.byKind[k]
		byKind[k] = src
		ordered = append(ordered, src)
	}
	s.byKind = nil
	return &Registry{
		byKind:  byKind,
		ordered: ordered,
		kinds:   kinds,
	}
}

// Registry is an immutable, sealed table of feed.sources@1 contributors.
type Registry struct {
	byKind  map[string]content.FeedSource
	ordered []content.FeedSource
	kinds   []string
}

// Get returns the feed source for a canonical kind if registered.
func (r *Registry) Get(kind string) (content.FeedSource, bool) {
	if r == nil {
		return content.FeedSource{}, false
	}
	if norm, ok := api.NormalizeKind(kind); ok {
		kind = norm
	} else {
		kind = strings.ToLower(strings.TrimSpace(kind))
	}
	src, ok := r.byKind[kind]
	return src, ok
}

// All returns all registered feed sources in deterministic ascending kind order.
func (r *Registry) All() []content.FeedSource {
	if r == nil {
		return nil
	}
	return slices.Clone(r.ordered)
}

// Kinds returns all registered feed kinds in deterministic ascending order.
func (r *Registry) Kinds() []string {
	if r == nil {
		return nil
	}
	return slices.Clone(r.kinds)
}
