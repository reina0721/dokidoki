package mongo

import (
	"context"
	"errors"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"
)

type receiver struct{ item Preparation }

func (s *receiver) AddSetup(item Preparation) error { s.item = item; return nil }

type indexCapture struct {
	n            string
	fields       []string
	view, source string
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
	if err := RegisterExports(ExportInputs{Setups: &out, Views: &index}); err != nil {
		t.Fatal(err)
	}
	if err := out.item.Ensure(t.Context(), client.Database("unopened")); err != nil || index.source != "user-invitation-codes" || index.view != "invitation_profile_links_v1" {
		t.Fatal(index, err)
	}
}

func (s *indexCapture) EnsureReadProjection(ctx context.Context, db *mongo.Database, name, source string, fields ...string) error {
	s.view, s.source = name, source
	if len(fields) != 2 || fields[0] != "assigneeUUID" || fields[1] != "invitationCode" {
		return errors.New("unexpected invitation export")
	}
	return ctx.Err()
}
