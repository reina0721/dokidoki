package store

import (
	"bytes"
	"context"
	"math"
	"time"

	"github.com/maypok86/otter/v2"
)

const (
	defaultMemMaxEntries = 32768
	noExpiryTTL          = 100 * 365 * 24 * time.Hour
)

type otterEntry struct {
	value []byte
	ttl   time.Duration
}

// memStore wraps otter/v2 lock-free W-TinyLFU in-memory cache, eliminating coarse
// map-mutex contention and random eviction drops under high concurrency.
type memStore struct {
	cache *otter.Cache[string, otterEntry]
}

func newMemStore(maxEntries int) *memStore {
	if maxEntries <= 0 {
		maxEntries = defaultMemMaxEntries
	}
	opts := &otter.Options[string, otterEntry]{
		MaximumSize: maxEntries,
		ExpiryCalculator: otter.ExpiryWritingFunc(func(e otter.Entry[string, otterEntry]) time.Duration {
			if e.Value.ttl <= 0 {
				return noExpiryTTL
			}
			if e.Value.ttl > time.Duration(math.MaxInt64/2) {
				return noExpiryTTL
			}
			return e.Value.ttl
		}),
	}
	c, err := otter.New(opts)
	if err != nil {
		// Fallback to minimal valid options if custom size was rejected.
		c, _ = otter.New(&otter.Options[string, otterEntry]{MaximumSize: defaultMemMaxEntries})
	}
	return &memStore{cache: c}
}

func (m *memStore) Get(ctx context.Context, key string) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if key == "" || m == nil || m.cache == nil {
		return nil, false, nil
	}
	it, ok := m.cache.GetIfPresent(key)
	if !ok {
		return nil, false, nil
	}
	return bytes.Clone(it.value), true, nil
}

func (m *memStore) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if key == "" || m == nil || m.cache == nil {
		return nil
	}
	if ttl < 0 {
		return ErrInvalidTTL
	}
	m.cache.Set(key, otterEntry{
		value: bytes.Clone(value),
		ttl:   ttl,
	})
	return nil
}

func (m *memStore) Delete(ctx context.Context, keys ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(keys) == 0 || m == nil || m.cache == nil {
		return nil
	}
	for _, k := range keys {
		if k != "" {
			m.cache.Invalidate(k)
		}
	}
	return nil
}

func (m *memStore) Close() error {
	if m == nil || m.cache == nil {
		return nil
	}
	m.cache.StopAllGoroutines()
	m.cache.InvalidateAll()
	return nil
}
