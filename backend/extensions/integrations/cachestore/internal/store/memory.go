package store

import (
	"bytes"
	"context"
	"sync"
	"time"
)

const defaultMemMaxEntries = 10000

type memEntry struct {
	value     []byte
	expiresAt time.Time // zero means no expiration
}

type memStore struct {
	mu         sync.RWMutex
	maxEntries int
	items      map[string]memEntry
}

func newMemStore(maxEntries int) *memStore {
	if maxEntries <= 0 {
		maxEntries = defaultMemMaxEntries
	}
	return &memStore{
		maxEntries: maxEntries,
		items:      make(map[string]memEntry),
	}
}

func (m *memStore) Get(ctx context.Context, key string) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if key == "" {
		return nil, false, nil
	}
	now := time.Now()
	m.mu.RLock()
	entry, ok := m.items[key]
	m.mu.RUnlock()
	if !ok {
		return nil, false, nil
	}
	if !entry.expiresAt.IsZero() && !now.Before(entry.expiresAt) {
		m.mu.Lock()
		if cur, exists := m.items[key]; exists && !cur.expiresAt.IsZero() && !now.Before(cur.expiresAt) {
			delete(m.items, key)
		}
		m.mu.Unlock()
		return nil, false, nil
	}
	return bytes.Clone(entry.value), true, nil
}

func (m *memStore) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if key == "" {
		return nil
	}
	if ttl < 0 {
		return ErrInvalidTTL
	}
	var exp time.Time
	now := time.Now()
	if ttl > 0 {
		exp = now.Add(ttl)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.items[key]; !exists && len(m.items) >= m.maxEntries {
		for k, v := range m.items {
			if !v.expiresAt.IsZero() && !now.Before(v.expiresAt) {
				delete(m.items, k)
			}
		}
		if len(m.items) >= m.maxEntries {
			for k := range m.items {
				delete(m.items, k)
				break
			}
		}
	}
	m.items[key] = memEntry{
		value:     bytes.Clone(value),
		expiresAt: exp,
	}
	return nil
}

func (m *memStore) Delete(ctx context.Context, keys ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(keys) == 0 {
		return nil
	}
	m.mu.Lock()
	for _, k := range keys {
		if k != "" {
			delete(m.items, k)
		}
	}
	m.mu.Unlock()
	return nil
}

func (m *memStore) Close() error {
	m.mu.Lock()
	clear(m.items)
	m.mu.Unlock()
	return nil
}
