package indexrepair

import (
	"crypto/rand"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestRetentionAndPreprovisionedLeastPrivilege(t *testing.T) {
	replica := mongotest.StartAuthReplica(t)
	ctx := replica.Context
	db := replica.Admin.Database("repair_storage_fixture")
	admin := New(mongoadapters.ForDatabase(db).Connection(), Defaults())
	if err := admin.PrepareStorage(ctx); err != nil {
		t.Fatal(err)
	}
	const user = "repair_app"
	grants := bson.A{bson.M{"resource": bson.M{"db": db.Name(), "collection": ""}, "actions": bson.A{"listCollections"}}}
	for _, name := range []string{WorkCollection, fenceCollection} {
		grants = append(grants, bson.M{"resource": bson.M{"db": db.Name(), "collection": name}, "actions": bson.A{"find", "listIndexes", "insert", "update"}})
	}
	if err := db.RunCommand(ctx, bson.D{{Key: "createRole", Value: user}, {Key: "privileges", Value: grants}, {Key: "roles", Value: bson.A{}}}).Err(); err != nil {
		t.Fatal("fixture role creation failed")
	}
	password := rand.Text()
	if err := db.RunCommand(ctx, bson.D{{Key: "createUser", Value: user}, {Key: "pwd", Value: password}, {Key: "roles", Value: bson.A{user}}}).Err(); err != nil {
		t.Fatal("fixture user creation failed")
	}
	appDB := replica.Client(t, db.Name(), user, password).Database(db.Name())
	limited := New(mongoadapters.ForDatabase(appDB).Connection(), Defaults())
	if err := limited.Prepare(ctx); err != nil {
		t.Fatal("prebuilt storage with no DDL grant:", err)
	}
	if err := limited.Enroll(ctx, 1); err != nil {
		t.Fatal(err)
	}
	c, ok, err := limited.Claim(ctx)
	if err != nil || !ok {
		t.Fatal("missing claim", err)
	}
	if ok, err := limited.Finish(ctx, c); err != nil || !ok {
		t.Fatal(err)
	}
	if _, err := appDB.Collection(WorkCollection).Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "reason", Value: 1}}}); !hasCode(err, 13) {
		t.Fatal("fixture has unexpected index privilege")
	}
	docs, err := db.Collection(WorkCollection).Indexes().ListSpecifications(ctx)
	if err != nil || len(docs) != 1 {
		t.Fatal("worker created index without privilege")
	}
	// Existing expiring definitions must be preserved and block new side effects.
	if _, err = db.Collection(WorkCollection).Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "dueAt", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(172800)}); err != nil {
		t.Fatal(err)
	}
	if err := limited.PrepareStorage(ctx); err == nil {
		t.Fatal("accepted TTL on pending work")
	}
	db2 := replica.Admin.Database("repair_capped_fixture")
	if err := db2.CreateCollection(ctx, WorkCollection, options.CreateCollection().SetCapped(true).SetSizeInBytes(1<<20)); err != nil {
		t.Fatal(err)
	}
	if err := New(mongoadapters.ForDatabase(db2).Connection(), Defaults()).PrepareStorage(ctx); err == nil {
		t.Fatal("accepted evicting collection")
	}
}

func TestManualPageIsOrderedBoundedAndSafeOnHistoricalReason(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	s := New(mongoadapters.ForDatabase(db).Connection(), Defaults())
	rows := make([]bson.M, 0, 40)
	for i := 40; i > 0; i-- {
		reason := "expired"
		if i%2 == 0 {
			reason = "fixture-private-value"
		}
		rows = append(rows, bson.M{"_id": int64(i), "state": "manual", "attempts": 8, "reason": reason, "unrelated": "private"})
	}
	if _, err := db.Collection(WorkCollection).InsertMany(ctx, rows); err != nil {
		t.Fatal(err)
	}
	first, err := s.Manual(ctx, 0)
	if err != nil || len(first) != 33 || first[0].ID != 1 || first[32].ID != 33 || first[0].Reason != "expired" || first[1].Reason != "unknown" {
		t.Fatal("invalid operator page", err)
	}
	rest, err := s.Manual(ctx, first[31].ID)
	if err != nil || len(rest) != 8 || rest[0].ID != 33 || rest[7].ID != 40 {
		t.Fatal("invalid continuation", err)
	}
	if _, err = s.Manual(ctx, -1); !errors.Is(err, errID) {
		t.Fatal("negative paging cursor accepted")
	}
}
