package driver

import (
	"context"
	"fmt"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"golang.org/x/sync/errgroup"
)

// EnsureCollections overlaps independent catalog and index operations without
// submitting all migration DDL at once. Wait also drains cancelled builds.
func (b *Backend) EnsureCollections(ctx context.Context, specs []datastore.CollectionSpec) error {
	group, work := errgroup.WithContext(ctx)
	group.SetLimit(4)
	for _, spec := range specs {
		if work.Err() != nil {
			break
		}
		group.Go(func() error {
			if err := b.EnsureCollection(work, spec); err != nil {
				return fmt.Errorf("prepare collection %q: %w", spec.Name, err)
			}
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return err
	}
	return ctx.Err()
}
