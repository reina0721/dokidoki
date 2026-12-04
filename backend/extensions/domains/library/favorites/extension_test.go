package favorites

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"testing"
)

type setups struct {
	got dbconn.Preparation
	err error
}

func (s *setups) AddSetup(v dbconn.Preparation) error { s.got = v; return s.err }
func TestSetupContribution(t *testing.T) {
	rejection := errors.New("duplicate owner")
	s := &setups{err: rejection}
	if err := RegisterSetups(SetupInputs{Setups: s}); !errors.Is(err, rejection) {
		t.Fatal(err)
	}
	if s.got.ID != "favorites" || s.got.Order != 100 || s.got.Suborder != 0 || s.got.Ensure == nil {
		t.Fatalf("unexpected preparation %+v", s.got)
	}
}
