// Package historyinspections exposes the real history owner's maintenance declarations to integration tests.
package historyinspections

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history"
)

type capture []maintenance.Index

func (c *capture) AddIndex(s maintenance.Index) error { *c = append(*c, s); return nil }
func Owner(t *testing.T) []maintenance.Index {
	t.Helper()
	var selected capture
	if err := history.RegisterIndexInspections(&selected); err != nil {
		t.Fatal(err)
	}
	return selected
}
