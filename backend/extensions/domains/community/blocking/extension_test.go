package blocking

import (
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type schemaCapture struct {
	schema datastore.SchemaSpec
	err    error
}

func (s *schemaCapture) AddSchema(v datastore.SchemaSpec) error { s.schema = v; return s.err }

func TestBlockPreparationUsesCompatibilityOrderAndReadIndexes(t *testing.T) {
	sink := new(schemaCapture)
	if err := RegisterSetup(SetupInputs{Schemas: sink}); err != nil || sink.schema.ID != "block" || sink.schema.Order != 40 || sink.schema.Suborder != 0 || len(sink.schema.Collections) == 0 {
		t.Fatalf("schema registration: %+v, %v", sink.schema, err)
	}

	ds := datastoretest.NewStore(t, "domains.blocking", sink.schema)
	stats, err := ds.Inspect(t.Context(), "blocklists")
	if err != nil {
		t.Fatal(err)
	}
	uniqueWanted := map[string]bool{"ruleId_1": false, "operatorUUID_1_type_1_value_1": false}
	nonUniqueWanted := map[string]bool{
		"createDateTime_1":                       false,
		"operatorUUID_1_type_1_createDateTime_1": false,
		"operatorUid_1_value_1_type_1":           false,
	}
	for _, index := range stats.Indexes {
		if _, ok := uniqueWanted[index.Name]; ok {
			if !index.Unique {
				t.Fatalf("expected unique index %s", index.Name)
			}
			uniqueWanted[index.Name] = true
		}
		if _, ok := nonUniqueWanted[index.Name]; ok {
			if index.Unique {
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
	if err := RegisterSetup(SetupInputs{Schemas: sink}); !errors.Is(err, sink.err) {
		t.Fatalf("contribution error %v", err)
	}
}
