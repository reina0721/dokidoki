package store

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/readplan"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestFavoritesReadCapacity(t *testing.T) {
	f := readplan.New(t)
	a := mongoadapters.ForDatabase(f.DB)
	f.Seed(t, "favorites", 1024, func(i int) bson.M {
		row := bson.M{"creator": i % 32, "favoritesId": i + 1}
		if i%64 == 0 {
			row["favoritesCover"] = nil
		}
		return row
	})
	// Historical embedders may supply just the required unique-index surface.
	if err := EnsureIndex(struct{ Indexes }{a})(f.Context, f.DB); err != nil {
		t.Fatal(err)
	}
	reader := New(dbconn.New(a.Database), nil)
	read := func(ctx context.Context) (readplan.Result, error) {
		rows, err := reader.ListFavorites(ctx, 0)
		return readplan.Result{Rows: rows}, err
	}
	old := f.Measure(t, "favorites.old", read)
	if err := EnsureIndex(a)(f.Context, f.DB); err != nil {
		t.Fatal(err)
	}
	current := f.Measure(t, "favorites.current", read)
	if len(current.Rows) != 32 {
		t.Fatal("folder count")
	}
	f.Compare(t, old, current, 1, 32, 32)
	f.Cancel(t, read)
	f.Seed(t, "favorites", 256, func(i int) bson.M { return bson.M{"creator": 0, "favoritesId": i + 1025} })
	f.CancelOnGetMore(t, read)
}
