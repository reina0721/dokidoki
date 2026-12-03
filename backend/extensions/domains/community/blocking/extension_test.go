//go:build !dokidoki_independent_store

package blocking

import (
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type setupCapture struct {
	setup Setup
	err   error
}

func (s *setupCapture) AddSetup(v Setup) error { s.setup = v; return s.err }

func TestBlockPreparationUsesCompatibilityOrderAndReadIndexes(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	sink := new(setupCapture)
	if err := RegisterSetup(SetupInputs{Setups: sink, Indexes: mongoadapters.Adapters()}); err != nil || sink.setup.ID != "block" || sink.setup.Order != 40 || sink.setup.Suborder != 0 || sink.setup.Ensure == nil {
		t.Fatalf("setup registration: %+v, %v", sink.setup, err)
	}
	names, err := db.ListCollectionNames(ctx, bson.D{})
	if err != nil || len(names) != 0 {
		t.Fatalf("registration created collections: %v, %v", names, err)
	}
	if err := sink.setup.Ensure(ctx, db); err != nil {
		t.Fatal(err)
	}
	indexes, err := db.Collection("blocklists").Indexes().ListSpecifications(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wanted := map[string]bool{"createDateTime_1": false, "operatorUUID_1_type_1_value_1": false, "operatorUUID_1_type_1_createDateTime_1": false}
	for _, index := range indexes {
		if _, ok := wanted[index.Name]; ok {
			if index.Unique != nil && *index.Unique {
				t.Fatalf("unexpected unique index %s", index.Name)
			}
			wanted[index.Name] = true
		}
	}
	for name, found := range wanted {
		if !found {
			t.Errorf("missing %s", name)
		}
	}
	sink.err = errors.New("closed receiver")
	if err := RegisterSetup(SetupInputs{Setups: sink, Indexes: nil}); !errors.Is(err, sink.err) {
		t.Fatalf("contribution error %v", err)
	}
}
