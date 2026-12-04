package store

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publicdetail"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestTransactionPrivateVideoProjectionNeverEntersPublicCache(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	adapter := mongoadapters.ForDatabase(db)
	for _, item := range []struct {
		c   string
		row bson.M
	}{
		{"videos", bson.M{"videoId": int64(41), "uploaderUUID": "u", "pendingReview": false, "title": "public", "_publicDetailRevision": int64(1)}},
		{"user-infos", bson.M{"UUID": "u", "username": "owner", "_publicDetailRevision": int64(1)}},
	} {
		if _, err := db.Collection(item.c).InsertOne(ctx, item.row); err != nil {
			t.Fatal(err)
		}
	}
	strict := Reader{DB: adapter.Connection(), Docs: adapter, Profiles: ProfileJoins{}}
	s := PublicDetails{Reader: strict}
	shared := publicdetail.New(strict, s, publicdetail.Settings{Mode: "l1", Namespace: "test", Percent: 100}, nil)
	defer shared.Close()
	rollback := errors.New("rollback fixture")
	err := adapter.Within(ctx, func(tx context.Context) error {
		if _, err := db.Collection("videos").UpdateOne(tx, bson.M{"videoId": 41}, bson.M{"$set": bson.M{"title": "uncommitted"}}); err != nil {
			return err
		}
		row, found, err := shared.FindDetail(tx, 41)
		if err != nil || !found || row["title"] != "uncommitted" {
			t.Fatal(row, found, err)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	rows, found, err := strict.FindDetail(ctx, 41)
	if err != nil || !found || rows["title"] != "public" {
		t.Fatal(rows, found, err)
	}
}

type detailDocuments = Documents

type lateDetailRows struct {
	detailDocuments
	err error
}

func (d lateDetailRows) AggregateRows(ctx context.Context, c *mongo.Collection, stages bson.A, opts ...options.Lister[options.AggregateOptions]) ([]map[string]any, error) {
	rows, err := d.detailDocuments.AggregateRows(ctx, c, stages, opts...)
	if err == nil && len(rows) > 1 {
		return nil, d.err
	}
	return rows, err
}
func TestPrimaryFallbackPreservesLateErrorAfterDuplicateLegacyAuthors(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	a := mongoadapters.ForDatabase(db)
	if _, err := db.Collection("videos").InsertOne(ctx, bson.M{"videoId": 1, "pendingReview": false, "uploaderUUID": "duplicate"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("user-infos").InsertMany(ctx, []any{bson.M{"UUID": "duplicate", "username": "first"}, bson.M{"UUID": "duplicate", "username": "second"}}); err != nil {
		t.Fatal(err)
	}
	late := errors.New("later batch failed")
	reader := Reader{DB: a.Connection(), Docs: lateDetailRows{a, late}, Profiles: ProfileJoins{}}
	src := PublicDetails{Reader: reader}
	for _, read := range []func(context.Context, int64) (map[string]any, bool, error){reader.FindDetail, src.Current} {
		if row, found, err := read(ctx, 1); found || row != nil || !errors.Is(err, late) {
			t.Fatal("later cursor error became a successful first row", row, found, err)
		}
	}
}
