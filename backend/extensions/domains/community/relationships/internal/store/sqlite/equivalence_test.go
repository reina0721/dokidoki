package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/relations"
	_ "modernc.org/sqlite"
	"path/filepath"
	"testing"
)

type host struct{ db *sql.DB }
type key struct{}

func (h host) Runner(ctx context.Context) (Runner, error) {
	if tx, ok := ctx.Value(key{}).(*sql.Tx); ok {
		return tx, nil
	}
	return h.db, nil
}
func (h host) RequireJoined(ctx context.Context) error {
	if _, ok := ctx.Value(key{}).(*sql.Tx); !ok {
		return transaction.ErrNotJoined
	}
	return nil
}
func (h host) Within(ctx context.Context, f func(context.Context) error) error {
	if h.RequireJoined(ctx) == nil {
		return f(ctx)
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(context.WithValue(ctx, key{}, tx)); err != nil {
		return err
	}
	return tx.Commit()
}

type testProfiles struct{}

func (testProfiles) CommunityProfileSourceV1() string { return "profile_community_v1" }
func fixture(t *testing.T) host {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "community.db")+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, stmt := range append(Schema(), `CREATE TABLE profile_community_v1(uuid,uid_json,username_json,nickname_json,avatar_json)`) {
		if _, err = db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	return host{db}
}

func TestSQLiteFollowingWindowCountsBeforeExpansionAndKeepsArchiveIdentity(t *testing.T) {
	h := fixture(t)
	ctx := t.Context()
	s := &Feed{DB: h, Boundary: h, Profiles: testProfiles{}}
	if err := s.ChangeEdge(ctx, "owner", "other", false, 1); !errors.Is(err, transaction.ErrNotJoined) {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`INSERT INTO follow_edges(wire_id,follower_uuid,following_uuid,created_ms) VALUES('9007199254740993','owner','multiple',20),('"missing"','owner','absent',10)`,
		`INSERT INTO profile_community_v1 VALUES('multiple','7','"A"','null',NULL),('multiple','7','"B"',NULL,NULL)`,
	} {
		if _, err := h.db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	var seen []string
	for n := range 3 {
		total, rows, err := s.Window(ctx, "owner", false, int64(n), 1)
		if err != nil || total != 2 || len(rows) != 1 {
			t.Fatal(total, rows, err)
		}
		row := rows[0]
		seen = append(seen, string(row.Username))
		if n < 2 && string(row.ID) != "9007199254740993" {
			t.Fatal("lost numeric legacy ID", row)
		}
		if string(row.Username) == `"A"` && string(row.Nickname) != "null" {
			t.Fatal("lost explicit null", row)
		}
	}
	if !((seen[0] == `"A"` && seen[1] == `"B"`) || (seen[0] == `"B"` && seen[1] == `"A"`)) || seen[2] != "" {
		t.Fatal(seen)
	}
	change := func(remove bool, now int64) error {
		return h.Within(ctx, func(tx context.Context) error {
			if err := s.ReserveWrite(tx); err != nil {
				return err
			}
			return s.ChangeEdge(tx, "owner", "multiple", remove, now)
		})
	}
	if err := change(false, 21); !errors.Is(err, relations.ErrFollowExists) {
		t.Fatal(err)
	}
	if _, err := h.db.Exec(`CREATE TRIGGER stop_delete BEFORE DELETE ON follow_edges BEGIN SELECT RAISE(ABORT,'interrupt archive'); END`); err != nil {
		t.Fatal(err)
	}
	if err := change(true, 30); err == nil {
		t.Fatal("removal committed")
	}
	var archive int64
	if err := h.db.QueryRow("SELECT count(*) FROM follow_archive").Scan(&archive); err != nil || archive != 0 {
		t.Fatal(archive, err)
	}
	if _, err := h.db.Exec("DROP TRIGGER stop_delete"); err != nil {
		t.Fatal(err)
	}
	if err := change(true, 34); err != nil {
		t.Fatal(err)
	}
	var id string
	var now int64
	if err := h.db.QueryRow("SELECT wire_id,removed_ms FROM follow_archive").Scan(&id, &now); err != nil || id != "9007199254740993" || now != 34 {
		t.Fatal(id, now, err)
	}
	if _, err := h.db.Exec(`INSERT INTO follow_edges(follower_uuid,following_uuid) VALUES('owner','absent')`); err != nil {
		t.Fatal(err)
	}
	one, err := s.IsFollowing(ctx, "owner", "absent")
	if err != nil || one {
		t.Fatal(one, err)
	}
	any, err := s.AnyFollowing(ctx, "owner", "absent")
	if err != nil || !any {
		t.Fatal(any, err)
	}
}
