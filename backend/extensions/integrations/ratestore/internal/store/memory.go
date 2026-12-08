package store

import (
	"sync"
	"time"
)

const defaultLimiterMaxKeys = 65536

type memLimiter struct {
	mu      sync.Mutex
	maxKeys int
	nowFn   func() time.Time
	buckets map[string][]time.Time
}

func newMemLimiter(maxKeys int) *memLimiter {
	if maxKeys <= 0 {
		maxKeys = defaultLimiterMaxKeys
	}
	return &memLimiter{
		maxKeys: maxKeys,
		nowFn:   time.Now,
		buckets: make(map[string][]time.Time),
	}
}

// Allow executes a sliding-window quota check in process memory.
func (m *memLimiter) Allow(key string, limit int, window time.Duration) (bool, time.Duration) {
	now := m.nowFn()
	cutoff := now.Add(-window)

	m.mu.Lock()
	defer m.mu.Unlock()

	ts := m.buckets[key]
	keep := 0
	for _, t := range ts {
		if t.After(cutoff) {
			ts[keep] = t
			keep++
		}
	}
	ts = ts[:keep]

	if len(ts) >= limit {
		m.buckets[key] = ts
		retry := window - now.Sub(ts[0])
		if retry < time.Millisecond {
			retry = time.Millisecond
		}
		return false, retry
	}

	if _, exists := m.buckets[key]; !exists && len(m.buckets) >= m.maxKeys {
		// Evict expired or stale buckets when hitting the table cap.
		for k, existing := range m.buckets {
			if len(existing) == 0 || !existing[len(existing)-1].After(cutoff) {
				delete(m.buckets, k)
			}
		}
		if len(m.buckets) >= m.maxKeys {
			for k := range m.buckets {
				delete(m.buckets, k)
				break
			}
		}
	}

	ts = append(ts, now)
	m.buckets[key] = ts
	return true, 0
}

func (m *memLimiter) Close() error {
	m.mu.Lock()
	clear(m.buckets)
	m.mu.Unlock()
	return nil
}
