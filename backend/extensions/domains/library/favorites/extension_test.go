package favorites

import (
	"errors"
	"testing"
)

type setups struct {
	got Setup
	err error
}

func (s *setups) AddSetup(v Setup) error { s.got = v; return s.err }
func TestSetupContribution(t *testing.T) {
	rejection := errors.New("duplicate owner")
	s := &setups{err: rejection}
	if err := RegisterSetups(SetupInputs{Setups: s, Indexes: nil}); !errors.Is(err, rejection) {
		t.Fatal(err)
	}
	if s.got.ID != "favorites" || s.got.Order != 100 || s.got.Suborder != 0 || s.got.Ensure == nil {
		t.Fatalf("unexpected preparation %+v", s.got)
	}
}
