package editions_test

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/editions/testdata/communityfacts"
	"github.com/reina0721/dokidoki/backend/tests/editions/testdata/libraryfacts"
	"github.com/reina0721/dokidoki/backend/tests/editions/testdata/videofacts"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

type identityAction struct {
	Video                 *videofacts.Request
	Library               *libraryfacts.Request
	Community             *communityfacts.Request
	Action, Email, Invite string
	Paths                 []string
}
type receiptState struct {
	ID, Outcome, Restoration string
	Revision                 int64
	Open                     bool
}
type identityFact struct{ Object, Outcome string }
type identityState struct {
	Video                              videofacts.State
	Library                            libraryfacts.State
	Community                          communityfacts.State
	Facts                              []identityFact
	UID, Counter, ClaimUID, Issuer     int64
	UUID, Token, Hint, Code, ClaimUUID string
	Used                               bool
	Accounts, Profiles, Settings       int
	Receipts                           []receiptState
}
type identityDatabase struct {
	Writer, Reader, VideoReader, Confirm, Audit []string
	invoke                                      func(identityAction) identityState
}

func (d identityDatabase) state(email, invite string) identityState {
	return d.invoke(identityAction{Action: "read", Email: email, Invite: invite})
}
func (d identityDatabase) do(op, email, invite string) {
	d.invoke(identityAction{Action: op, Email: email, Invite: invite, Paths: identityAdminPaths})
}
func identityStorage(t *testing.T, edition string) identityDatabase {
	t.Helper()
	if edition == "sqlite" {
		return identitySQL(t)
	}
	dir := t.TempDir()
	bin := executable(dir, "identity-witness")
	goCommand(t, filepath.Join("..", ".."), "", "test", "-c", "-mod=readonly", "-o", bin, "./tests/editions/testdata/identity-mongo")
	cmd := exec.Command(bin, "-test.run=^TestIdentityWitness$")
	cmd.Dir = dir
	cmd.Env = testcheckout.RuntimeEnv()
	if exe := os.Getenv("DOKIDOKI_TEST_MONGOD_EXE"); exe != "" {
		cmd.Env = append(cmd.Env, "DOKIDOKI_TEST_MONGOD_EXE="+exe)
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		in.Close()
		if err := cmd.Wait(); err != nil {
			t.Error("identity witness terminated", err)
		}
	})
	enc, dec := json.NewEncoder(in), json.NewDecoder(out)
	var d identityDatabase
	if err = dec.Decode(&d); err != nil {
		t.Fatal("isolated identity witness startup", err)
	}
	d.invoke = func(action identityAction) identityState {
		t.Helper()
		if err := enc.Encode(action); err != nil {
			t.Fatal(err)
		}
		var s identityState
		if err := dec.Decode(&s); err != nil {
			t.Fatal(fmt.Sprintf("%+v %+v %+v", action.Community, action.Library, action.Video), "independent Mongo observation", err)
		}
		return s
	}
	return d
}
func identitySQL(t *testing.T) identityDatabase {
	path := filepath.Join(t.TempDir(), "identity.db")
	settings := []string{"SQLITE_PATH=" + path}
	return identityDatabase{Writer: settings, VideoReader: []string{"SQLITE_PATH=" + path, "SQLITE_MODE=reader"}, Reader: []string{"SQLITE_PATH=" + path, "SQLITE_MODE=reader"}, Confirm: settings, invoke: func(a identityAction) identityState {
		t.Helper()
		dsn := path
		if a.Video != nil && a.Video.Op == "state" || a.Library != nil && a.Library.Op == "state" || a.Action == "read" || a.Action == "audit" || a.Community != nil && a.Community.Op == "state" {
			dsn = "file:" + filepath.ToSlash(path) + "?mode=ro"
		}
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if a.Video != nil {
			return identityState{Video: videoSQL(t, db, *a.Video)}
		}
		if a.Library != nil {
			return identityState{Library: librarySQL(t, db, *a.Library)}
		}
		if a.Community != nil {
			return identityState{Community: communitySQL(t, db, *a.Community)}
		}
		exec := func(q string, args ...any) {
			t.Helper()
			if _, err := db.Exec(q, args...); err != nil {
				t.Fatal(a.Action, err)
			}
		}
		var s identityState
		switch a.Action {
		case "supersede":
			exec("UPDATE verification_email_challenges SET code='updated-generation',generation='successor' WHERE owner=?", a.Email)
		case "age-issuer":
			exec("UPDATE accounts SET created_ms=1 WHERE uuid=?", a.Email)
		case "invite":
			exec("INSERT INTO invitations(code_json,disabled,creator_uid) VALUES(json_quote(?),0,0)", a.Invite)
		case "block-profile":
			exec(`CREATE TRIGGER abort_profile BEFORE INSERT ON profiles BEGIN SELECT RAISE(ABORT,'injected');END`)
		case "allow-profile":
			exec("DROP TRIGGER abort_profile")
		case "operator":
			exec("INSERT INTO rbac_roles(uuid,name) VALUES('seed-admin','edition-operator')")
			for n, p := range identityAdminPaths {
				exec("INSERT INTO rbac_role_paths(role_id,ordinal,path) SELECT row_id,?,? FROM rbac_roles WHERE name='edition-operator'", n, p)
			}
			exec("UPDATE account_role SET role_key='edition-operator' WHERE ordinal=0 AND account_key=(SELECT uuid FROM account_credentials WHERE email_lower=?)", a.Email)
		case "audit":
			action := a.Email
			if action == "" {
				action = "accounts.register"
			}
			rows, err := db.Query("SELECT object,outcome FROM audit_facts WHERE action=?", action)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			for rows.Next() {
				var f identityFact
				if err = rows.Scan(&f.Object, &f.Outcome); err != nil {
					t.Fatal(err)
				}
				s.Facts = append(s.Facts, f)
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
		case "read":
			read := func(q string, args []any, dest ...any) {
				t.Helper()
				err := db.QueryRow(q, args...).Scan(dest...)
				if err != nil && !errors.Is(err, sql.ErrNoRows) {
					t.Fatal("independent SQLite observation", err)
				}
			}
			read("SELECT a.uid,a.uuid,a.token,a.bootstrap_hint FROM accounts a JOIN account_credentials c ON c.uuid=a.uuid WHERE c.email_lower=?", []any{a.Email}, &s.UID, &s.UUID, &s.Token, &s.Hint)
			read("SELECT count(*) FROM accounts", nil, &s.Accounts)
			read("SELECT count(*) FROM profiles", nil, &s.Profiles)
			read("SELECT count(*) FROM profile_settings", nil, &s.Settings)
			read("SELECT value FROM account_uid_sequence", nil, &s.Counter)
			read("SELECT coalesce(assignee_uid,0),coalesce(assignee_uuid,''),coalesce(creator_uid,0) FROM invitations WHERE code=?", []any{a.Invite}, &s.ClaimUID, &s.ClaimUUID, &s.Issuer)
			read("SELECT code,used FROM verification_email_challenges WHERE kind='general' AND owner=?", []any{a.Email}, &s.Code, &s.Used)
			rows, err := db.Query("SELECT id,outcome,restoration,revision,open FROM verification_delivery_receipts ORDER BY reserved_at,id")
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			for rows.Next() {
				var receipt receiptState
				if err := rows.Scan(&receipt.ID, &receipt.Outcome, &receipt.Restoration, &receipt.Revision, &receipt.Open); err != nil {
					t.Fatal(err)
				}
				s.Receipts = append(s.Receipts, receipt)
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
		default:
			t.Fatal("unknown identity fixture operation", a.Action)
		}
		return s
	}}
}

var identityAdminPaths = []string{"/rbac/createRbacApiPath", "/rbac/createRbacRole", "/rbac/updateApiPathPermissionsForRole", "/rbac/adminUpdateUserRole", "/rbac/getRbacApiPath", "/rbac/adminGetUserRolesByUid"}
