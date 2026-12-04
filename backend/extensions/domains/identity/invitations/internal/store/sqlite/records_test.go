package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
)

type connection struct{ runner Runner }

func (c connection) Runner(context.Context) (Runner, error) { return c.runner, nil }

func TestInvitationCodesKeepProjectionCardinalityAndClaimAtomicity(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "invitations.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range Schema() {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	s := Store{connection{db}}
	v := api.Invitation{CreatorUID: 8, CreatorUUID: "issuer", Code: "KIRA-0000-0001", Generated: 101, Created: 101, Edited: 101}
	if err := s.InsertInvitation(ctx, v); err != nil {
		t.Fatal(err)
	}
	if err := s.InsertInvitation(ctx, v); !errors.Is(err, api.ErrCodeTaken) {
		t.Fatal("duplicate invitation", err)
	}
	for _, cutoff := range []int64{100, 101} {
		got, err := s.IssuedSince(ctx, 8, cutoff)
		if err != nil || got != (cutoff == 100) {
			t.Fatal("weekly cutoff", cutoff, got, err)
		}
	}
	if _, err := s.Claim(ctx, v.Code, 9, "member", 123); err == nil {
		t.Fatal("detached claim")
	}
	claim := func(rollback bool) {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		joined := Store{connection{tx}}
		ok, err := joined.Claim(ctx, v.Code, 9, "member", 123)
		if err != nil || !ok {
			t.Fatal("first claim", ok, err)
		}
		ok, err = joined.Claim(ctx, v.Code, 10, "late", 124)
		if err != nil || ok {
			t.Fatal("duplicate claim", ok, err)
		}
		if !rollback {
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
		}
	}
	claim(true)
	row, err := s.Invitation(ctx, v.Code)
	if err != nil || row.Assignee != nil {
		t.Fatal(row, err)
	}
	claim(false)
	row, err = s.Invitation(ctx, v.Code)
	if err != nil || row.Assignee == nil || *row.Assignee != 9 || row.AssigneeUUID != "member" || row.Used == nil || *row.Used != 123 {
		t.Fatal(row, err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO invitations(code_json,assignee_uuid,creator_uid,wire_id) VALUES (NULL,'member',7,'{"k":1}'),('null','other',6,'9007199254740993')`); err != nil {
		// A unique Mongo invitation key treats missing and null as the same key.
		if _, err := db.ExecContext(ctx, `INSERT INTO invitations(code_json,assignee_uuid,creator_uid,wire_id) VALUES (NULL,'member',7,'{"k":1}')`); err != nil {
			t.Fatal(err)
		}
	} else {
		t.Fatal("unique missing/null invitation key not enforced")
	}
	links, err := s.ProfileInvitationCodes(ctx, []string{"member", "missing", "member"})
	if err != nil || len(links) != 1 || len(links["member"]) != 2 || string(links["member"][0]) != `"KIRA-0000-0001"` || links["member"][1] != nil {
		t.Fatal("missing or duplicate profile links", links, err)
	}
	items, err := s.MyInvitations(ctx, 7)
	if err != nil || len(items) != 1 || string(items[0].ID) != `{"k":1}` || items[0].Code != "" {
		t.Fatal("legacy list row", items, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE invitations SET code_json='null' WHERE assignee_uuid='member' AND code_json IS NULL`); err != nil {
		t.Fatal(err)
	}
	links, err = s.ProfileInvitationCodes(ctx, []string{"member"})
	if err != nil || string(links["member"][1]) != "null" {
		t.Fatal("explicit null link lost", links, err)
	}
	batch, err := s.Inspection().Inspect(ctx)
	if err != nil || len(batch) != 2 || batch[0].Count != 1 || batch[1].Count != 1 {
		t.Fatal("inspection", batch, err)
	}
	items, err = s.MyInvitations(ctx, 8)
	if err != nil || len(items) != 1 || !json.Valid(items[0].ID) {
		t.Fatal("new list row", items, err)
	}
}
