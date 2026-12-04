package maintenance

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
)

func TestInspectionOwnsItsIndexPlan(t *testing.T) {
	probe := new(mongotest.IndexProbe)
	probe.Check(t, inspection(probe), "history", "history.watch-day", "video-watch-records", true, false, "accountId", "videoId", "watchDay")
}
