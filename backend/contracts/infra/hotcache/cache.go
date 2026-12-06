// Package hotcache defines an optional, bounded, instance-local L1 cache and
// singleflight contract. Implementations must enforce strict entry/byte limits,
// isolate namespaces per consumer, and never retain unbounded state.
package hotcache

import (
	"context"
	"errors"
	"time"
)

// ErrInvalidSpec reports an invalid namespace specification (empty/illegal name
// or non-positive capacity bounds).
var ErrInvalidSpec = errors.New("hotcache: invalid namespace specification")

// Spec configures one isolated read-model cache namespace.
type Spec struct {
	// Name is a bounded metric identifier (lowercase ASCII letters, digits, '-' or '.').
	Name string
	// MaxEntries bounds the maximum cached entries across all shards.
	MaxEntries int
	// MaxBytes bounds the maximum estimated backing bytes across all shards.
	MaxBytes int64
	// DefaultTTL is the default entry lifetime. Non-positive disables caching
	// while still allowing singleflight coalescing.
	DefaultTTL time.Duration
	// MaxEntryBytes optionally caps one entry's backing bytes. Defaults to MaxBytes/4 (min 1).
	MaxEntryBytes int64
	// Shards optionally sets shard count (rounded up to a power of two). Defaults to 32.
	Shards int
	// LoadTimeout bounds detached shared singleflight loads. Defaults to 5s.
	LoadTimeout time.Duration
}

// Entry carries one loaded value along with its estimated memory footprint and optional TTL.
type Entry struct {
	Value any
	Bytes int64
	// TTL overrides Spec.DefaultTTL when > 0. A negative value bypasses caching
	// while still returning Value to waiting callers.
	TTL time.Duration
}

// Namespace is an isolated bounded L1 cache with singleflight coalescing.
type Namespace interface {
	GetOrLoad(ctx context.Context, key string, load func(context.Context) (Entry, error)) (any, error)
	Get(ctx context.Context, key string) (any, bool)
	Set(ctx context.Context, key string, entry Entry)
	Delete(key string)
	Purge()
}

// Factory opens isolated cache namespaces bound to the host's lifecycle, clock, and telemetry.
type Factory interface {
	Namespace(spec Spec) (Namespace, error)
}

// Load fetches or coalesces a typed value from ns. If ns is nil, load executes directly.
func Load[T any](ctx context.Context, ns Namespace, key string, load func(context.Context) (T, int64, time.Duration, error)) (T, error) {
	if ns == nil {
		v, _, _, err := load(ctx)
		return v, err
	}
	raw, err := ns.GetOrLoad(ctx, key, func(loadCtx context.Context) (Entry, error) {
		v, size, ttl, err := load(loadCtx)
		if err != nil {
			return Entry{}, err
		}
		return Entry{Value: v, Bytes: size, TTL: ttl}, nil
	})
	if err != nil {
		var zero T
		return zero, err
	}
	if raw == nil {
		var zero T
		return zero, nil
	}
	v, ok := raw.(T)
	if !ok {
		var zero T
		return zero, errors.New("hotcache: unexpected cached value type")
	}
	return v, nil
}
