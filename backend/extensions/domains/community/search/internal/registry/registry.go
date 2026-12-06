// Package registry collects passive search.sources@1 contributions during assembly
// and seals them into an immutable read-only source table.
package registry

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
)

// Sources collects passive search.sources@1 contributions before binding seals them.
type Sources struct {
	mu     sync.Mutex
	sealed bool
	byKind map[string]content.SearchSource
}

// NewSources constructs an empty passive contribution receiver for search.sources@1.
func NewSources() *Sources {
	return &Sources{}
}

// Kind returns the stable contribution identity required by slot search.sources@1.
func (*Sources) Kind(spec content.SearchSource) string {
	if normalized, ok := api.NormalizeKind(spec.Kind); ok && normalized != api.KindAll {
		return normalized
	}
	return strings.ToLower(strings.TrimSpace(spec.Kind))
}

// AddSearchSource validates and registers one cross-genre local search source before sealing.
func (s *Sources) AddSearchSource(spec content.SearchSource) error {
	if s == nil {
		return errors.New("nil search source receiver")
	}
	kind := s.Kind(spec)
	if kind == "" {
		return errors.New("search source requires a non-empty kind")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sealed {
		return errors.New("search source receiver is already sealed")
	}
	if s.byKind == nil {
		s.byKind = make(map[string]content.SearchSource)
	}
	if _, dup := s.byKind[kind]; dup {
		return errors.New("duplicate search source kind")
	}
	spec.Kind = kind
	s.byKind[kind] = spec
	return nil
}

// Seal freezes collected contributions into an immutable Registry.
func (s *Sources) Seal() *Registry {
	if s == nil {
		return &Registry{byKind: map[string]content.SearchSource{}}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sealed = true
	kinds := slices.Sorted(maps.Keys(s.byKind))
	byKind := make(map[string]content.SearchSource, len(kinds))
	ordered := make([]content.SearchSource, 0, len(kinds))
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

// Registry is an immutable, sealed table of search.sources@1 contributors.
type Registry struct {
	byKind  map[string]content.SearchSource
	ordered []content.SearchSource
	kinds   []string
}

// Get returns the search source for a canonical kind if registered.
func (r *Registry) Get(kind string) (content.SearchSource, bool) {
	if r == nil {
		return content.SearchSource{}, false
	}
	if norm, ok := api.NormalizeKind(kind); ok {
		kind = norm
	} else {
		kind = strings.ToLower(strings.TrimSpace(kind))
	}
	src, ok := r.byKind[kind]
	return src, ok
}

// All returns all registered search sources in deterministic ascending kind order.
func (r *Registry) All() []content.SearchSource {
	if r == nil {
		return nil
	}
	return slices.Clone(r.ordered)
}

// ForKinds returns the registered search sources matching the requested kinds
// (or all registered sources when kinds is empty).
func (r *Registry) ForKinds(kinds []string) []content.SearchSource {
	if r == nil {
		return nil
	}
	if len(kinds) == 0 {
		return r.All()
	}
	out := make([]content.SearchSource, 0, len(kinds))
	seen := make(map[string]bool, len(kinds))
	for _, raw := range kinds {
		norm, ok := api.NormalizeKind(raw)
		if !ok || norm == api.KindAll {
			continue
		}
		if seen[norm] {
			continue
		}
		seen[norm] = true
		if src, found := r.byKind[norm]; found {
			out = append(out, src)
		}
	}
	return out
}

// Kinds returns all registered search kinds in deterministic ascending order.
func (r *Registry) Kinds() []string {
	if r == nil {
		return nil
	}
	return slices.Clone(r.kinds)
}
