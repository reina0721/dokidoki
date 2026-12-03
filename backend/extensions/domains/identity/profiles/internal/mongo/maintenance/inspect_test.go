package maintenance

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
)

func TestInspectionOwnsItsIndexPlan(t *testing.T) {
	probe := new(mongotest.IndexProbe)
	probe.Check(t, Inspection(probe), "profiles", "profiles.settings-uuid", "user-settings", true, false, "UUID")
}
