package invitations

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"
)

type receiver struct{ item dbconn.Preparation }

func (s *receiver) AddSetup(item dbconn.Preparation) error { s.item = item; return nil }

func TestInvitationContributesOnlyItsUniqueKeyInLegacyGroup(t *testing.T) {
	var out receiver
	if err := RegisterSetups(SetupInputs{Setups: &out}); err != nil {
		t.Fatal(err)
	}
	if out.item.ID != "invitations" || out.item.Order != 20 || out.item.Suborder != 2 {
		t.Fatal(out.item)
	}
	ctx, db := mongotest.MongoDatabase(t, 0)
	if err := out.item.Ensure(ctx, dbconn.New(func() *mongo.Database { return db })); err != nil {
		t.Fatal(err)
	}
	coll := db.Collection("user-invitation-codes")
	rows, err := coll.Indexes().ListSpecifications(ctx)
	if err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
	for _, row := range rows {
		if row.Name != "_id_" && (row.Name != "invitationCode_1" || row.Unique == nil || !*row.Unique) {
			t.Fatal(row)
		}
	}
}

// The original embedding signature remains available to callers with default sources.
var _ func(transport.Routes, Dependencies) error = RegisterHTTP
