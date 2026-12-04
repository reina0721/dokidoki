package sqlite_test

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"path/filepath"
	"testing"

	adapter "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/adapters/sqlite"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store/sqlite"
	_ "modernc.org/sqlite"
)

type accountDB struct{ db *sql.DB }

func (d accountDB) Runner(context.Context) (store.Runner, error) { return d.db, nil }
func (d accountDB) AddSetup(setup adapter.Setup) error {
	for _, stmt := range setup.Statements {
		if _, err := d.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func TestSQLiteAccountSubjectsPreserveSessionAndLookupSemantics(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "accounts.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	conn := accountDB{db}
	if err := adapter.RegisterSetup(conn); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO accounts(uuid,uid,token,bootstrap_hint) VALUES ('Alpha',0,'sessionA','hintA'),('alpha',12,'sessionB','hintB'),('unassigned',NULL,NULL,NULL)"); err != nil {
		t.Fatal(err)
	}
	// Full unique indexes reserve a single missing/null key as on the
	// established store. Non-empty credential keys remain case sensitive.
	for _, row := range []struct {
		uuid       string
		uid, token any
	}{
		{"Alpha", 77, "other"}, {"other", 12, "other"}, {"other", 77, "sessionB"},
		{"other", nil, "other"}, {"other", 77, nil},
	} {
		if _, err := db.Exec("INSERT INTO accounts(uuid,uid,token) VALUES(?,?,?)", row.uuid, row.uid, row.token); err == nil {
			t.Fatal("accepted conflicting account identity")
		}
	}
	s, err := adapter.BindSubjects(conn)
	if err != nil {
		t.Fatal(err)
	}
	zero, twelve, negative, unsafe := int64(0), int64(12), int64(-1), int64(1<<53)
	for _, sample := range []struct {
		subject api.Subject
		token   string
		valid   bool
	}{
		{api.Subject{UID: &zero}, "sessionA", true}, {api.Subject{UUID: "Alpha"}, "sessionA", true},
		{api.Subject{UUID: "ALPHA"}, "sessionA", false}, {api.Subject{UUID: "Alpha"}, "sessiona", false},
		{api.Subject{UID: &twelve}, "sessionA", false}, {api.Subject{UID: &negative}, "sessionA", false},
		{api.Subject{UID: &unsafe}, "sessionA", false}, {api.Subject{UID: &twelve, UUID: "alpha"}, "sessionB", false},
		{api.Subject{}, "sessionA", false}, {api.Subject{UUID: "Alpha"}, "", false},
	} {
		if got, err := s.ValidSession(ctx, sample.subject, sample.token); err != nil || got != sample.valid {
			t.Fatalf("session result %v, error %v", got, err)
		}
	}
	for _, sample := range []struct {
		uid        int64
		hint, want string
	}{{12, "hintB", "alpha"}, {12, "hintb", ""}, {12, "", ""}, {0, "hintA", ""}, {13, "hintB", ""}} {
		got, err := s.HintUUID(ctx, sample.uid, sample.hint)
		if err != nil || got != sample.want {
			t.Fatal("bootstrap hint mismatch")
		}
	}
	if got, err := s.TargetUUID(ctx, 12); err != nil || got != "alpha" {
		t.Fatal("target uid mismatch")
	}
	if _, err := s.TargetUUID(ctx, 12.5); !api.IsMissing(err) || !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("missing target lost its classification")
	}
	group := make([]float64, 40000)
	group = append(group, 12, 12, 12.5, math.NaN(), math.Inf(1), 1<<63)
	pairs, err := s.UIDs(ctx, group)
	if err != nil || len(pairs) != 2 || pairs[0].UID != 0 || pairs[0].UUID != "Alpha" || pairs[1].UID != 12 || pairs[1].UUID != "alpha" {
		t.Fatal("set lookup lost a matching account or repeated a member")
	}
	if empty, err := s.UIDs(ctx, nil); err != nil || empty != nil {
		t.Fatal("unexpected empty account list")
	}
	if uuid, uid, err := s.ProfileAccount(ctx, api.Subject{UID: &twelve}, "sessionB"); err != nil || uuid != "alpha" || uid != 12 {
		t.Fatal("profile uid/token did not match")
	}
	if uuid, uid, err := s.ProfileAccount(ctx, api.Subject{UUID: "unassigned"}, ""); err != nil || uuid != "unassigned" || uid != 0 {
		t.Fatal("profile without assigned uid changed")
	}
	for _, subject := range []api.Subject{{UUID: "Alpha"}, {}, {UID: &zero, UUID: "Alpha"}} {
		if _, _, err := s.ProfileAccount(ctx, subject, "wrong"); !api.IsMissing(err) || !errors.Is(err, sql.ErrNoRows) {
			t.Fatal("profile absence lost its classification")
		}
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	if _, _, err := s.ProfileAccount(canceled, api.Subject{UUID: "Alpha"}, ""); !errors.Is(err, context.Canceled) {
		t.Fatal("lookup swallowed cancellation")
	}
}
