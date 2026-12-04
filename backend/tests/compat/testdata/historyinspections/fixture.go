// Package historyinspections exposes the real history owner's maintenance declarations to integration tests.
package historyinspections

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	history "github.com/reina0721/dokidoki/backend/extensions/domains/library/history/adapters/mongo"
)

type capture []maintenance.Inspection

func (c *capture) AddInspection(s maintenance.Inspection) error { *c = append(*c, s); return nil }

type Inputs = history.InspectionInputs

func Owner(t *testing.T, in Inputs) maintenance.Inspection {
	t.Helper()
	var selected capture
	in.Out = &selected
	if err := history.RegisterIndexInspections(in); err != nil {
		t.Fatal(err)
	}
	if len(selected) != 1 {
		t.Fatal("unexpected number of owner actions")
	}
	return selected[0]
}
