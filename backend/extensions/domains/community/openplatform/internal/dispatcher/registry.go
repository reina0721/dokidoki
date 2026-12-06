// Package dispatcher implements webhook HMAC-SHA256 signing & exponential-backoff delivery,
// official bot slash-command dispatch, and gorilla/feeds RSS/Atom/JSON Feed rendering.
package dispatcher

import (
	"errors"
	"maps"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

// SyndicationSources collects passive syndication.sources@1 contributions during assembly.
type SyndicationSources struct {
	sources map[string]content.SyndicationSource
}

// NewSyndicationSources constructs the passive receiver for slot syndication.sources@1.
func NewSyndicationSources() *SyndicationSources {
	return &SyndicationSources{
		sources: make(map[string]content.SyndicationSource),
	}
}

// SourceKind returns the unique contribution identity for slot syndication.sources@1.
func (*SyndicationSources) SourceKind(src content.SyndicationSource) string {
	return strings.ToLower(strings.TrimSpace(src.Scope))
}

// AddSyndicationSource registers one passive feed source by scope ("user", "anthology", "circle", "tag").
func (s *SyndicationSources) AddSyndicationSource(src content.SyndicationSource) error {
	if s == nil {
		return errors.New("syndication source receiver is nil")
	}
	scope := s.SourceKind(src)
	if scope == "" || src.Fetch == nil {
		return errors.New("syndication source requires non-empty scope and fetch callback")
	}
	if _, exists := s.sources[scope]; exists {
		return errors.New("duplicate syndication source for scope " + scope)
	}
	src.Scope = scope
	s.sources[scope] = src
	return nil
}

// Seal produces an immutable snapshot for concurrent read-only feed rendering.
func (s *SyndicationSources) Seal() *SyndicationRegistry {
	if s == nil || len(s.sources) == 0 {
		return &SyndicationRegistry{sources: map[string]content.SyndicationSource{}}
	}
	return &SyndicationRegistry{sources: maps.Clone(s.sources)}
}

// SyndicationRegistry is the immutable runtime registry of passive feed sources.
type SyndicationRegistry struct {
	sources map[string]content.SyndicationSource
}

// Lookup returns the registered SyndicationSource for scope, if any.
func (r *SyndicationRegistry) Lookup(scope string) (content.SyndicationSource, bool) {
	if r == nil {
		return content.SyndicationSource{}, false
	}
	src, ok := r.sources[strings.ToLower(strings.TrimSpace(scope))]
	return src, ok
}
