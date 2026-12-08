package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func next(ctx context.Context, ds datastore.Store) (int64, error) {
	// A restored database can contain folders even when the sequence collection is missing.
	var last struct {
		ID int64 `store:"favoritesId"`
	}
	err := ds.Collection(collectionFavorites).FindOne(
		ctx,
		datastore.All(),
		datastore.FindOneOptions{
			Sort:       []datastore.SortField{datastore.Desc("favoritesId")},
			Projection: []string{"favoritesId"},
		},
		&last,
	)
	if err != nil && !errors.Is(err, datastore.ErrNotFound) {
		return 0, err
	}
	if last.ID > 0 {
		if _, err := ds.EnsureSequenceAtLeast(ctx, "favorites", last.ID); err != nil {
			return 0, err
		}
	}
	return ds.NextSequence(ctx, "favorites", 1)
}
