package sqlite_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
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

type txKey struct{}
type accountHost struct{ accountDB }

func (h accountHost) Runner(ctx context.Context) (store.Runner, error) {
	if tx, ok := ctx.Value(txKey{}).(*sql.Tx); ok {
		return tx, nil
	}
	return h.db, nil
}
func (h accountHost) RequireJoined(ctx context.Context) error {
	if _, ok := ctx.Value(txKey{}).(*sql.Tx); !ok {
		return transaction.ErrNotJoined
	}
	return nil
}
func (h accountHost) Within(ctx context.Context, fn func(context.Context) error) error {
	if h.RequireJoined(ctx) == nil {
		return fn(ctx)
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(context.WithValue(ctx, txKey{}, tx)); err != nil {
		return err
	}
	return tx.Commit()
}
func TestSQLiteAccountCredentialCASFactorAndIssuerLocks(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "accounts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	h := accountHost{accountDB{db}}
	for _, setup := range []func(adapter.SetupSink) error{adapter.RegisterSetup, adapter.RegisterMaintenanceSetup, adapter.RegisterCredentialSetup} {
		if err := setup(h); err != nil {
			t.Fatal(err)
		}
	}
	out, err := adapter.BindStore(adapter.StoreInputs{Database: h, Transactions: h, Boundary: h})
	if err != nil {
		t.Fatal(err)
	}
	a := api.Credentials{UUID: "actor", Email: "Case@example.test", EmailLower: "case@example.test", Token: "old", Hint: "hint", Password: "digest", Factor: "none", Roles: []string{"user"}, Created: 41}
	abort := errors.New("abort registration")
	create := func(tx context.Context) error {
		n, err := out.Credentials.NextUID(tx)
		if err != nil {
			return err
		}
		a.UID = &n
		return out.Credentials.InsertAccount(tx, a)
	}
	if err := h.Within(ctx, func(tx context.Context) error {
		if err := create(tx); err != nil {
			return err
		}
		return abort
	}); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	if err := h.Within(ctx, create); err != nil || *a.UID != 1 {
		t.Fatal(a.UID, err)
	}
	current, err := out.Credentials.ByEmail(ctx, "CASE@example.test")
	if err != nil || current.Password != "digest" {
		t.Fatal(current.UUID, err)
	}
	if err := out.Factors.EnrollFactor(ctx, "actor", "old", "totp", 42); err != nil {
		t.Fatal(err)
	}
	if err := out.Credentials.SetPassword(ctx, current, "other", "new", "new-hint", 43); !api.IsMissing(err) {
		t.Fatal("stale factor allowed credential CAS", err)
	}
	if err := out.Factors.DisableFactor(ctx, "actor", "old", "wrong", "totp", 43); !api.IsMissing(err) {
		t.Fatal(err)
	}
	if err := out.Factors.FinishTOTPLogin(ctx, "actor", "old", true, 44); err != nil {
		t.Fatal(err)
	}
	if err := h.Within(ctx, func(tx context.Context) error {
		uuid, at, restore, err := out.InvitationIssuer.LockIssuer(tx, 1, "old")
		if err != nil || uuid != "actor" || at != 41 {
			t.Fatalf("issuer %s %d: %v", uuid, at, err)
		}
		if err := restore(); err != nil {
			return err
		}
		if _, _, _, err := out.InvitationIssuer.LockIssuer(tx, 1, "bad"); !errors.Is(err, transaction.ErrNotFound) {
			t.Fatalf("issuer absence %v", err)
		}
		uid, restore, err := out.SessionLock.LockSession(tx, "actor", "old")
		if err != nil || uid != 1 {
			t.Fatalf("session %d: %v", uid, err)
		}
		if err := restore(); err != nil {
			return err
		}
		return out.Roles.SetRoles(tx, api.Subject{UUID: "actor"}, []string{"blocked"}, 45)
	}); err != nil {
		t.Fatal(err)
	}
	if err := out.Credentials.SetEmail(ctx, current, "New@example.test", 46); err != nil {
		t.Fatal(err)
	}
	if err := out.Credentials.SetPassword(ctx, current, "bad", "new", "new-hint", 47); !api.IsMissing(err) {
		t.Fatalf("stale email %v", err)
	}
	fresh, err := out.Credentials.BySession(ctx, "actor", "old")
	if err != nil || fresh.Email != "New@example.test" || len(fresh.Roles) != 1 || fresh.Roles[0] != "blocked" {
		t.Fatal("credential state", err)
	}
	if err := out.Credentials.SetPassword(ctx, fresh, "new-digest", "new-token", "new-hint", 47); err != nil {
		t.Fatal(err)
	}
	facts, err := adapter.BindProfileSource(h)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE accounts SET wire_id='{"big":9007199254740993}',profile_fields='{"totalCount":7}' WHERE uuid='actor'`); err != nil {
		t.Fatal(err)
	}
	self, err := facts.SelfProfileFacts(ctx, "actor", "new-token")
	if err != nil || len(self) != 1 || string(self[0]["_id"]) != `{"big":9007199254740993}` || self[0]["password_digest"] != nil {
		t.Fatal(self, err)
	}
	public, found, err := facts.PublicProfileFacts(ctx, 1)
	if err != nil || !found || string(public["roles"]) != `["blocked"]` || public["email"] != nil {
		t.Fatal(public, found, err)
	}
	var fields string
	if err := db.QueryRow("SELECT doc_json FROM account_profile_reviews_v1 WHERE uuid='actor'").Scan(&fields); err != nil {
		t.Fatal(err)
	}
	var review map[string]json.RawMessage
	if err := json.Unmarshal([]byte(fields), &review); err != nil || string(review["totalCount"]) != "7" || string(review["_id"]) != `{"big":9007199254740993}` {
		t.Fatal(fields, err)
	}
}

func TestSQLiteMembershipProjectionPreservesOrderedRolesAndPresence(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "roles.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	h := accountHost{accountDB{db}}
	for _, setup := range []func(adapter.SetupSink) error{adapter.RegisterSetup, adapter.RegisterMaintenanceSetup, adapter.RegisterCredentialSetup} {
		if err := setup(h); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO accounts(uuid,uid,token) VALUES('actor',1,'token')`); err != nil {
		t.Fatal(err)
	}
	repo, err := adapter.BindStore(adapter.StoreInputs{Database: h, Transactions: h, Boundary: h})
	if err != nil {
		t.Fatal(err)
	}
	facts, err := adapter.BindProfileSource(h)
	if err != nil {
		t.Fatal(err)
	}
	read := func(want string) {
		t.Helper()
		rows, err := facts.SelfProfileFacts(ctx, "actor", "token")
		if err != nil || len(rows) != 1 || string(rows[0]["roles"]) != want {
			t.Fatalf("self roles %v: %v", rows, err)
		}
		var projected sql.NullString
		if err := db.QueryRow("SELECT roles_json FROM account_rbac_members WHERE uuid='actor'").Scan(&projected); err != nil || projected.Valid != (want != "") || projected.String != want {
			t.Fatalf("member roles %v: %v", projected, err)
		}
	}
	read("")
	if _, err := db.Exec(`UPDATE accounts SET roles_form='legacy',profile_fields='{"roles":"blocked"}' WHERE uuid='actor'`); err != nil {
		t.Fatal(err)
	}
	read(`"blocked"`)
	for _, tc := range []struct {
		roles []string
		want  string
	}{{nil, "null"}, {[]string{}, "[]"}, {[]string{"user", "admin", "user"}, `["user","admin","user"]`}} {
		if err := h.Within(ctx, func(tx context.Context) error {
			return repo.Roles.SetRoles(tx, api.Subject{UUID: "actor"}, tc.roles, 3)
		}); err != nil {
			t.Fatal(err)
		}
		read(tc.want)
	}
	var n int
	if err := db.QueryRow("SELECT count(*) FROM account_role WHERE account_key='actor' AND role_key='user'").Scan(&n); err != nil || n != 2 {
		t.Fatal(n, err)
	}
}
