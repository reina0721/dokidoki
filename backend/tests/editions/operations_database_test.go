package editions_test

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

type storedFact struct {
	ID, Correlation, Action, Actor, Object, Outcome string
	Occurred, Confirmed, Expires                    time.Time
}
type operatorState struct {
	Counter, Fence, Phase int64
	Owner, Status         string
	Facts                 []storedFact
}
type operatorDatabase struct {
	Writer, Reader, Audit []string
	observe               func(*testing.T, string) operatorState
}

func operationsDatabase(t *testing.T, kind string) operatorDatabase {
	t.Helper()
	if kind == "sqlite" {
		return sqliteOperations(t)
	}
	dir := t.TempDir()
	witness := executable(dir, "operator-witness")
	goCommand(t, filepath.Join("..", ".."), "", "test", "-c", "-mod=readonly", "-o", witness, "./tests/editions/testdata/ops-mongo")
	cmd := exec.Command(witness, "-test.run=^TestOwnedOperatorWitness$")
	cmd.Dir = dir
	views, err := filepath.Abs(filepath.Join("..", "..", "tools", "retentionviews", "views.json"))
	if err != nil {
		t.Fatal(err)
	}
	cmd.Env = append(testcheckout.RuntimeEnv(), "EDITION_VIEWS="+views)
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
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		in.Close()
		if err := cmd.Wait(); err != nil {
			t.Errorf("isolated witness exited: %v", err)
		}
	})
	recv := json.NewDecoder(out)
	var db operatorDatabase
	if err := recv.Decode(&db); err != nil {
		t.Fatal("acquiring isolated authenticated replica failed", err)
	}
	db.observe = func(t *testing.T, op string) operatorState {
		t.Helper()
		if _, err := fmt.Fprintln(in, op); err != nil {
			t.Fatal("send database witness operation")
		}
		var state operatorState
		if err := recv.Decode(&state); err != nil {
			t.Fatalf("independent reader failed during %s", op)
		}
		return state
	}
	return db
}

func sqliteOperations(t *testing.T) operatorDatabase {
	t.Helper()
	path := filepath.Join(t.TempDir(), "operator.db")
	db := operatorDatabase{Writer: []string{"SQLITE_PATH=" + path}, Reader: []string{"SQLITE_PATH=" + path, "SQLITE_MODE=reader"}}
	db.observe = func(t *testing.T, op string) operatorState {
		t.Helper()
		dsn := path
		if op == "reader-denied" || op == "state" || op == "facts" {
			p := filepath.ToSlash(path)
			if p[0] != '/' {
				p = "/" + p
			}
			dsn = (&url.URL{Scheme: "file", Path: p, RawQuery: "mode=ro"}).String()
		}
		conn, err := sql.Open("sqlite", dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		exec := func(query string, args ...any) {
			t.Helper()
			if _, err := conn.Exec(query, args...); err != nil {
				t.Fatalf("SQLite witness %s: %v", op, err)
			}
		}
		var s operatorState
		switch op {
		case "seed":
			exec("DELETE FROM maintenance_checkpoints")
			exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<130) INSERT INTO accounts(uuid,uid,token,bootstrap_hint)
				SELECT printf('U%03d',i),i,printf('fixture-secret-%d',i),CASE i WHEN 1 THEN 'fixture-hint' END FROM n`)
			exec("INSERT INTO account_credentials(uuid,password_digest,password_hint,authenticator_type) VALUES('U001','fixture-digest','fixture-password-hint','totp')")
		case "invalid-account":
			exec("INSERT INTO accounts(uuid,uid,token) VALUES('invalid',0,'fixture-invalid')")
		case "replace-with-max":
			exec("UPDATE accounts SET uid=9223372036854775807 WHERE uuid='invalid'")
		case "block-checkpoint":
			exec(`CREATE TRIGGER stop_checkpoint BEFORE UPDATE OF status ON maintenance_checkpoints WHEN NEW.status='complete' BEGIN SELECT RAISE(ABORT,'fixture'); END`)
		case "allow-checkpoint":
			exec("DROP TRIGGER stop_checkpoint")
		case "busy", "expire":
			until := time.Now().Add(time.Hour)
			if op == "expire" {
				until = time.Unix(1, 0)
			}
			exec("UPDATE maintenance_checkpoints SET lease_until=? WHERE id='accounts.uid' AND status='running'", until.UnixMilli())
		case "state":
			if err := conn.QueryRow("SELECT coalesce(max(value),0) FROM account_uid_sequence").Scan(&s.Counter); err != nil {
				t.Fatal(err)
			}
			err := conn.QueryRow("SELECT fence,phase,owner,status FROM maintenance_checkpoints WHERE id='accounts.uid'").Scan(&s.Fence, &s.Phase, &s.Owner, &s.Status)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				t.Fatal(err)
			}
		case "block-facts":
			exec(`CREATE TRIGGER stop_facts BEFORE INSERT ON audit_facts WHEN NEW.action='telemetry.level.reset' BEGIN SELECT RAISE(ABORT,'fixture'); END`)
		case "allow-facts":
			exec("DROP TRIGGER stop_facts")
		case "facts":
			rows, err := conn.Query("SELECT id,correlation_id,action,actor,object,outcome,occurred_at,confirmed_at,expires_at FROM audit_facts WHERE action='telemetry.level.reset'")
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			for rows.Next() {
				var f storedFact
				var at, confirmed, expires int64
				if err := rows.Scan(&f.ID, &f.Correlation, &f.Action, &f.Actor, &f.Object, &f.Outcome, &at, &confirmed, &expires); err != nil {
					t.Fatal(err)
				}
				f.Occurred = time.UnixMilli(at).UTC()
				f.Confirmed = time.UnixMilli(confirmed).UTC()
				f.Expires = time.UnixMilli(expires).UTC()
				s.Facts = append(s.Facts, f)
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
		case "reader-denied":
			if _, err := conn.Exec("DELETE FROM audit_facts WHERE id='no-such-event'"); err == nil {
				t.Fatal("read-only connection removed audit facts")
			}
		default:
			t.Fatalf("unknown fixture action %q", op)
		}
		return s
	}
	return db
}
