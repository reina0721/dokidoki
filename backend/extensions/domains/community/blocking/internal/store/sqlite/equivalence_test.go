package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/list"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
	_ "modernc.org/sqlite"
	"path/filepath"
	"strconv"
	"sync"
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

func TestSQLiteBlockQuotaAndArchivesAreAtomic(t *testing.T) {
	h := fixture(t)
	ctx := t.Context()
	s := &Blocks{DB: h, Boundary: h, Tx: h, Profiles: testProfiles{}}
	k := rules.BlockMutation{Kind: rules.BlockRegex, MaxBeforeInsert: 3}
	if err := s.Change(ctx, "operator", 7, k, "regex", 12); !errors.Is(err, transaction.ErrNotJoined) {
		t.Fatal(err)
	}
	change := func(m rules.BlockMutation, value string) error {
		return h.Within(ctx, func(tx context.Context) error {
			if err := s.ReserveWrite(tx); err != nil {
				return err
			}
			return s.Change(tx, "operator", 7, m, value, 12)
		})
	}
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := range 8 {
		wg.Go(func() { results <- change(k, strconv.Itoa(i)) })
	}
	wg.Wait()
	close(results)
	var successes int
	for err := range results {
		if err == nil {
			successes++
		} else if !errors.Is(err, rules.ErrBlockQuota) {
			t.Fatal(err)
		}
	}
	if successes != 4 {
		t.Fatal(successes)
	}
	for _, stmt := range []string{
		`INSERT INTO block_rules(wire_id,owner_uuid,owner_uid,kind,value,created_ms) VALUES('9007199254740993','operator',77,'block','other',123),('"no-profile"','operator',77,'block','missing',100),('"incoming"',NULL,2,'block','operator',2)`,
		`INSERT INTO profile_community_v1 VALUES('other','2','"Alpha"','null',NULL),('other','2','"Beta"',NULL,NULL)`,
	} {
		if _, err := h.db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Page(ctx, list.Window{Owner: "operator", Kind: "block", Page: 1, Size: 1})
	if err != nil || got.Count != 2 || len(got.Items) != 2 {
		t.Fatal(got, err)
	}
	hasNull := false
	for _, row := range got.Items {
		raw, _ := json.Marshal(row.ID)
		if string(raw) != "9007199254740993" {
			t.Fatal("legacy ID", string(raw))
		}
		hasNull = hasNull || row.Nickname != nil
	}
	if !hasNull {
		t.Fatal("explicit null omitted")
	}
	outgoing, incoming, hidden, err := s.BlockRelations(ctx, "operator", "other", 2)
	if err != nil || !outgoing || !incoming || hidden {
		t.Fatal(outgoing, incoming, hidden, err)
	}
	if _, err := h.db.Exec(`CREATE TRIGGER stop_delete BEFORE DELETE ON block_rules BEGIN SELECT RAISE(ABORT,'interrupted'); END`); err != nil {
		t.Fatal(err)
	}
	rem := rules.BlockMutation{Kind: rules.BlockUser, Remove: true}
	if err := change(rem, "other"); err == nil {
		t.Fatal("archive deletion succeeded")
	}
	var count int64
	if err := h.db.QueryRow("SELECT count(*) FROM block_archive").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	if _, err := h.db.Exec("DROP TRIGGER stop_delete"); err != nil {
		t.Fatal(err)
	}
	if err := change(rem, "other"); err != nil {
		t.Fatal(err)
	}
	var id string
	var original, actor int64
	if err := h.db.QueryRow("SELECT wire_id,owner_uid,actor_uid FROM block_archive").Scan(&id, &original, &actor); err != nil || original != 77 || actor != 7 || id != "9007199254740993" {
		t.Fatal(id, original, actor, err)
	}
	if _, err := h.db.Exec(`INSERT INTO block_rules(owner_uuid,kind,value) VALUES('operator','tag','3e1')`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Page(ctx, list.Window{Owner: "operator", Kind: "tag", Page: 1, Size: 2}); err == nil {
		t.Fatal("invalid tag ID was accepted")
	}
}

func TestSQLiteHistoricalRuleValueRejectsNonTextAndKeepsNull(t *testing.T) {
	h := fixture(t)
	s := Blocks{DB: h}
	_, err := h.db.Exec(`INSERT INTO block_rules(owner_uuid,kind,value_json) VALUES('legacy','regex','null'),('legacy','keyword','42')`)
	if err != nil {
		t.Fatal(err)
	}
	called := 0
	err = s.VisitRules(t.Context(), "legacy", func(kind string, value *string) error {
		if kind != "regex" || value != nil {
			t.Fatal(kind, value)
		}
		called++
		return nil
	})
	if err == nil || called != 1 {
		t.Fatal(called, err)
	}
}
