package blocking

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type setupCapture struct {
	setup docconn.Preparation
	err   error
}

func (s *setupCapture) AddSetup(v docconn.Preparation) error { s.setup = v; return s.err }

func TestBlockPreparationUsesCompatibilityOrderAndReadIndexes(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	sink := new(setupCapture)
	if err := RegisterSetup(SetupInputs{Setups: sink}); err != nil || sink.setup.ID != "block" || sink.setup.Order != 40 || sink.setup.Suborder != 0 || sink.setup.Ensure == nil {
		t.Fatalf("setup registration: %+v, %v", sink.setup, err)
	}
	names, err := db.ListCollectionNames(ctx, bson.D{})
	if err != nil || len(names) != 0 {
		t.Fatalf("registration created collections: %v, %v", names, err)
	}
	if err := sink.setup.Ensure(ctx, docconn.New(func() *mongo.Database { return db })); err != nil {
		t.Fatal(err)
	}
	indexes, err := db.Collection("blocklists").Indexes().ListSpecifications(ctx)
	if err != nil {
		t.Fatal(err)
	}
	uniqueWanted := map[string]bool{"ruleId_1": false, "operatorUUID_1_type_1_value_1": false}
	nonUniqueWanted := map[string]bool{
		"createDateTime_1":                      false,
		"operatorUUID_1_type_1_createDateTime_1": false,
		"operatorUid_1_value_1_type_1":          false,
	}
	for _, index := range indexes {
		if _, ok := uniqueWanted[index.Name]; ok {
			if index.Unique == nil || !*index.Unique {
				t.Fatalf("expected unique index %s", index.Name)
			}
			uniqueWanted[index.Name] = true
		}
		if _, ok := nonUniqueWanted[index.Name]; ok {
			if index.Unique != nil && *index.Unique {
				t.Fatalf("unexpected unique index %s", index.Name)
			}
			nonUniqueWanted[index.Name] = true
		}
	}
	for name, found := range uniqueWanted {
		if !found {
			t.Errorf("missing unique index %s", name)
		}
	}
	for name, found := range nonUniqueWanted {
		if !found {
			t.Errorf("missing index %s", name)
		}
	}
	sink.err = errors.New("closed receiver")
	if err := RegisterSetup(SetupInputs{Setups: sink}); !errors.Is(err, sink.err) {
		t.Fatalf("contribution error %v", err)
	}
}
