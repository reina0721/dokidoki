package sqlite

import (
	"context"
	"database/sql"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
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

func fixture(t *testing.T) host {
	t.Helper()
	db, e := sql.Open("sqlite", filepath.Join(t.TempDir(), "content.db")+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	for _, q := range append(Schema(), "CREATE TABLE fixture_incoming(owner_uuid TEXT,target_uuid TEXT)", "CREATE TABLE fixture_author(uuid TEXT,username_json TEXT,nickname_json TEXT,avatar_json TEXT,signature_json TEXT,gender_json TEXT)") {
		if _, e = db.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	return host{db}
}

type visibility struct{ viewer string }

func (visibility) PublicAuthorSourceV1() string  { return "fixture_author" }
func (visibility) IncomingBlockSourceV1() string { return "fixture_incoming" }
func (v visibility) ForSession(context.Context, string, string) (RuleSet, error) {
	return RuleSet{Viewer: v.viewer, Keywords: []string{"hidden"}}, nil
}
func (v visibility) ForHint(context.Context, int64, string) (RuleSet, error) {
	return RuleSet{Viewer: v.viewer, Keywords: []string{"hidden"}}, nil
}
func (v visibility) CompileContentText(r RuleSet) (func(*string, *string) (bool, error), error) {
	return func(author, text *string) (bool, error) {
		return r.Viewer == "" || text == nil || *text != "hidden", nil
	}, nil
}
