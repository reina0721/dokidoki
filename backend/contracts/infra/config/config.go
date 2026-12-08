// Package config declares the configuration facet visible during assembly
// and the Tier 0 local-key lock policy protecting infrastructure bindings.
package config

import (
	"context"
	"path"
	"slices"
	"strings"
)

type Section interface {
	Lookup(key string) (string, bool)
}

// Values implements Section over an in-memory map of configuration keys.
type Values map[string]string

func (v Values) Lookup(key string) (string, bool) {
	value, ok := v[key]
	return value, ok
}

type Revision interface {
	Section
	Number() uint64
}
type Watcher interface {
	Watch(context.Context, func(Revision) error) error
}

// FieldError lets a loader identify an invalid key without exposing its value.
type FieldError struct{ Field string }

func (e *FieldError) Error() string { return "invalid configuration field " + e.Field }

// InvalidField preserves the issuing section's owner for validation deferred
// until a configured operation is selected. The host checks the declared keys.
func InvalidField(s Section, field string) error {
	if scoped, ok := s.(interface{ InvalidField(string) error }); ok {
		return scoped.InvalidField(field)
	}
	return &FieldError{Field: field}
}

// DefaultLocalKeyPatterns returns the minimal Tier 0 bootstrap key prefixes
// pinned to local process configuration so runtime console edits cannot
// disconnect the ConfigStore itself or expose its envelope master key.
// All business data stores, caches, object stores, search engines, and
// extension bindings remain dynamically editable from the admin console.
func DefaultLocalKeyPatterns() []string {
	return []string{
		"bootstrap.config_store.*",
		"bootstrap.master_key",
		"bootstrap.cluster_mode",
	}
}

// LocalKeyPolicy evaluates whether a configuration key or namespace field is
// pinned to Tier 0 local bootstrap configuration (read-only in dynamic consoles).
type LocalKeyPolicy struct {
	Patterns []string
}

// NewLocalKeyPolicy merges default mandatory infrastructure locks with user-defined patterns.
func NewLocalKeyPolicy(extra []string) LocalKeyPolicy {
	seen := make(map[string]bool, len(extra)+5)
	patterns := make([]string, 0, len(extra)+5)
	for _, list := range [][]string{DefaultLocalKeyPatterns(), extra} {
		for _, raw := range list {
			p := strings.TrimSpace(raw)
			if p == "" || seen[p] {
				continue
			}
			seen[p] = true
			patterns = append(patterns, p)
		}
	}
	slices.Sort(patterns)
	return LocalKeyPolicy{Patterns: patterns}
}

// IsLocked reports whether namespace or namespace.fieldKey matches any local-key lock pattern.
func (p LocalKeyPolicy) IsLocked(namespace, fieldKey string) bool {
	ns := strings.TrimSpace(namespace)
	fk := strings.TrimSpace(fieldKey)
	full := ns
	if ns != "" && fk != "" {
		full = ns + "." + fk
	} else if ns == "" {
		full = fk
	}
	if full == "" {
		return false
	}
	for _, pattern := range p.Patterns {
		if matchDotPattern(pattern, full) || (ns != "" && matchDotPattern(pattern, ns)) {
			return true
		}
	}
	return false
}

// matchDotPattern matches dotted configuration keys with '*' wildcards without regex overhead.
func matchDotPattern(pattern, value string) bool {
	if pattern == "*" || pattern == value {
		return true
	}
	if prefix, ok := strings.CutSuffix(pattern, ".*"); ok {
		return value == prefix || strings.HasPrefix(value, prefix+".")
	}
	// Replace dots with slashes so path.Match provides safe bounded globbing per segment.
	matched, err := path.Match(strings.ReplaceAll(pattern, ".", "/"), strings.ReplaceAll(value, ".", "/"))
	return err == nil && matched
}
