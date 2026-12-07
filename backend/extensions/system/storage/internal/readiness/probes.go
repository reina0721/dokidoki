package readiness

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

// Collection aggregates write-readiness probes contributed by active storage engines.
type Collection struct {
	mu     sync.RWMutex
	probes []storageport.ReadinessProbe
}

func NewCollection() *Collection {
	return &Collection{}
}

func (c *Collection) ProbeID(p storageport.ReadinessProbe) string {
	return p.ID
}

func (c *Collection) AddProbe(p storageport.ReadinessProbe) error {
	id := strings.TrimSpace(p.ID)
	if id == "" || p.Check == nil {
		return errors.New("storage readiness probe requires ID and Check function")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, existing := range c.probes {
		if existing.ID == id {
			return fmt.Errorf("duplicate storage readiness probe %q", id)
		}
	}
	p.ID = id
	c.probes = append(c.probes, p)
	return nil
}

// CheckAll verifies every registered storage engine probe in deterministic ID order.
func (c *Collection) CheckAll(ctx context.Context) error {
	c.mu.RLock()
	snapshot := slices.Clone(c.probes)
	c.mu.RUnlock()

	slices.SortFunc(snapshot, func(a, b storageport.ReadinessProbe) int {
		return strings.Compare(a.ID, b.ID)
	})
	var errs []error
	for _, p := range snapshot {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			break
		}
		if err := p.Check(ctx); err != nil {
			errs = append(errs, fmt.Errorf("storage probe %s (%s): %w", p.ID, p.StoreID, err))
		}
	}
	return errors.Join(errs...)
}
