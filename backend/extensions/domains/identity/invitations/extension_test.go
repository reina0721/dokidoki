package invitations

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"
)

type receiver struct{ item Preparation }

func (s *receiver) AddSetup(item Preparation) error { s.item = item; return nil }

type indexCapture struct {
	n      string
	fields []string
}

func (s *indexCapture) EnsureUniqueFields(ctx context.Context, c *mongo.Collection, fields ...string) error {
	s.n = c.Name()
	s.fields = fields
	return ctx.Err()
}
func TestInvitationContributesOnlyItsUniqueKeyInLegacyGroup(t *testing.T) {
	var out receiver
	var index indexCapture
	if err := RegisterSetups(SetupInputs{Setups: &out, Indexes: &index}); err != nil {
		t.Fatal(err)
	}
	if out.item.ID != "invitations" || out.item.Order != 20 || out.item.Suborder != 2 {
		t.Fatal(out.item)
	}
	client, err := mongo.Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer client.Disconnect(t.Context())
	if err = out.item.Ensure(t.Context(), client.Database("unopened")); err != nil || index.n != "user-invitation-codes" || len(index.fields) != 1 || index.fields[0] != "invitationCode" {
		t.Fatal(index, err)
	}
}

// The original embedding signature remains available to callers with default sources.
var _ func(transport.Routes, Dependencies) error = RegisterHTTP
