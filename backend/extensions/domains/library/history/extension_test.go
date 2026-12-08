package history

import (
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

type setups struct {
	got datastore.SchemaSpec
	err error
}

func (s *setups) AddSchema(v datastore.SchemaSpec) error { s.got = v; return s.err }
func TestSetupContribution(t *testing.T) {
	rejection := errors.New("duplicate owner")
	s := &setups{err: rejection}
	if err := RegisterSetups(SetupInputs{Schemas: s}); !errors.Is(err, rejection) {
		t.Fatal(err)
	}
	if s.got.ID != "history" || s.got.Order != 80 || s.got.Suborder != 0 || len(s.got.Collections) != 5 {
		t.Fatalf("unexpected schema %+v", s.got)
	}
}
