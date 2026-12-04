package profiles

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type setupSink struct{ item dbconn.Preparation }

func (s *setupSink) AddSetup(p dbconn.Preparation) error { s.item = p; return nil }

func TestProfilesSetupOrder(t *testing.T) {
	var s setupSink
	if err := RegisterSetups(SetupInputs{Setups: &s}); err != nil || s.item.ID != "profiles" || s.item.Order != 20 || s.item.Suborder != 1 {
		t.Fatalf("unexpected profiles setup: %+v err=%v", s.item, err)
	}
}

var _ func(RouteInputs) error = BindRoutes
