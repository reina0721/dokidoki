//go:build !dokidoki_independent_store

package videos

import (
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"testing"
)

type setupCapture struct{ rows []dbconn.Preparation }

func (s *setupCapture) AddSetup(setup dbconn.Preparation) error {
	s.rows = append(s.rows, setup)
	return nil
}

func TestVideoSetupRetainsManagementRank(t *testing.T) {
	s := &setupCapture{}
	if err := RegisterSetup(SetupInputs{Setups: s}); err != nil {
		t.Fatal(err)
	}
	if len(s.rows) != 1 || s.rows[0].ID != "video-management" || s.rows[0].Order != 50 || s.rows[0].Suborder != 0 || s.rows[0].Ensure == nil {
		t.Fatal(s.rows)
	}
}
