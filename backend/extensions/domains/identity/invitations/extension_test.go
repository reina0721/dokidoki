package invitations

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type receiver struct{ item datastore.SchemaSpec }

func (s *receiver) AddSchema(item datastore.SchemaSpec) error { s.item = item; return nil }

func TestInvitationContributesOnlyItsUniqueKeyInLegacyGroup(t *testing.T) {
	var out receiver
	if err := RegisterSetups(SetupInputs{Schemas: &out}); err != nil {
		t.Fatal(err)
	}
	if out.item.ID != "invitations" || out.item.Order != 20 || out.item.Suborder != 2 {
		t.Fatal(out.item)
	}
	ds := datastoretest.NewStore(t, "domains.invitations", out.item)
	stats, err := ds.Inspect(t.Context(), "user-invitation-codes")
	if err != nil {
		t.Fatal(err)
	}
	seen := make(map[string]datastore.IndexInfo, len(stats.Indexes))
	for _, row := range stats.Indexes {
		seen[row.Name] = row
	}
	codeIdx, ok := seen["invitationCode_1"]
	if !ok || !codeIdx.Unique {
		t.Fatalf("missing or non-unique invitationCode_1 index: %+v", stats.Indexes)
	}
	genIdx, ok := seen["invitations_creator_generated"]
	if !ok || genIdx.Unique {
		t.Fatalf("missing or unique invitations_creator_generated index: %+v", stats.Indexes)
	}
}

var _ func(HTTPInputs) error = BindSources
