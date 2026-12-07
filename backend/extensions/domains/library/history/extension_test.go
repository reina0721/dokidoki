package history

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"testing"
)

type setups struct {
	got docconn.Preparation
	err error
}

func (s *setups) AddSetup(v docconn.Preparation) error { s.got = v; return s.err }
func TestSetupContribution(t *testing.T) {
	rejection := errors.New("duplicate owner")
	s := &setups{err: rejection}
	if err := RegisterSetups(SetupInputs{Setups: s}); !errors.Is(err, rejection) {
		t.Fatal(err)
	}
	if s.got.ID != "history" || s.got.Order != 80 || s.got.Suborder != 0 || s.got.Ensure == nil {
		t.Fatalf("unexpected preparation %+v", s.got)
	}
}
