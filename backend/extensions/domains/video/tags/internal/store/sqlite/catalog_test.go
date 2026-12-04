package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/catalog"
	_ "modernc.org/sqlite"
	"path/filepath"
	"reflect"
	"sort"
	"sync"
	"testing"
)

type catalogDB struct{ db *sql.DB }
type txKey struct{}

func (h catalogDB) Runner(ctx context.Context) (Runner, error) {
	if tx, ok := ctx.Value(txKey{}).(*sql.Tx); ok {
		return tx, nil
	}
	return h.db, nil
}
func (h catalogDB) Within(ctx context.Context, f func(context.Context) error) error {
	if _, ok := ctx.Value(txKey{}).(*sql.Tx); ok {
		return f(ctx)
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = f(context.WithValue(ctx, txKey{}, tx)); err != nil {
		return err
	}
	return tx.Commit()
}
func TestSQLiteTagsMigrateBlockSourceAndRollBackDuplicateNamesAndCounter(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "tags.db")+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, s := range Schema() {
		if _, err = db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = db.Exec(`INSERT INTO video_tags(tag_id,doc_json) VALUES(50,'{"_id":"abcdef0123456789abcdef01","tagId":50,"extra":{"old":true},"tagNameList":[{"lang":"ja","tagName":[{"name":"先","isDefault":false}]}]}')`); err != nil {
		t.Fatal(err)
	}
	for _, s := range CatalogSchema() {
		if _, err = db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	h := catalogDB{db}
	repo := catalog.Repository{Raw: Store{DB: h, Tx: h}, Snapshots: catalog.Snapshots{IDs: testIDs(t)}}
	old, err := repo.Search(ctx, "^先$")
	if err != nil || len(old) != 1 || old[0].TagID != 50 || old[0].TagNameList[0].ID != "" || old[0].TagNameList[0].TagName[0].IsDefault == nil || *old[0].TagNameList[0].TagName[0].IsDefault {
		t.Fatal(old, err)
	}
	blocks := BlockDocuments{DB: h}
	docs, err := blocks.BlockTagDocuments(ctx, []int32{50})
	if err != nil || len(docs[50]) != 1 || !json.Valid(docs[50][0]) {
		t.Fatal(docs, err)
	}
	var oldDoc map[string]any
	if err = json.Unmarshal(docs[50][0], &oldDoc); err != nil || oldDoc["extra"].(map[string]any)["old"] != true {
		t.Fatal(oldDoc, err)
	}
	submit := func(name string) (int64, error) {
		return repo.Create(ctx, []api.TagLanguage{{Lang: "en", TagName: []api.TagName{{Name: name, IsDefault: new(false)}, {Name: name, IsOriginalTagName: new(true)}}}})
	}
	var wg sync.WaitGroup
	type result struct {
		id  int64
		err error
	}
	ch := make(chan result, 2)
	for _, name := range []string{"alpha", "Beta"} {
		wg.Go(func() { id, err := submit(name); ch <- result{id, err} })
	}
	wg.Wait()
	close(ch)
	var ids []int64
	for r := range ch {
		if r.err != nil {
			t.Fatal(r.err)
		}
		ids = append(ids, r.id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if !reflect.DeepEqual(ids, []int64{51, 52}) {
		t.Fatal(ids)
	}
	if _, err = submit("alpha"); err == nil {
		t.Fatal("two tags claimed the same name")
	}
	var counter, owners, names int64
	if err = db.QueryRow(`SELECT (SELECT value FROM tag_catalog_counter),(SELECT count(*) FROM tag_name_owners),(SELECT count(*) FROM tag_names)`).Scan(&counter, &owners, &names); err != nil || counter != 52 || owners != 3 || names != 5 {
		t.Fatal(counter, owners, names, err)
	}
	hits, err := repo.Search(ctx, "(?<=al)PHA$")
	if err != nil || len(hits) != 1 || len(hits[0].TagNameList[0].TagName) != 2 {
		t.Fatal(hits, err)
	}
	if hits[0].TagNameList[0].TagName[0].IsOriginalTagName != nil || hits[0].TagNameList[0].TagName[1].IsDefault != nil {
		t.Fatal("missing flags changed", hits)
	}
	all, err := repo.ByIDs(ctx, []float64{51, 52, 51, 49.5})
	if err != nil || len(all) != 2 {
		t.Fatal(all, err)
	}
	if _, err = db.Exec("DELETE FROM tag_catalog_counter"); err != nil {
		t.Fatal(err)
	}
	if _, err = submit("never"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("missing counter inserted a tag", err)
	}
}

func testIDs(t *testing.T) entropy.EmbeddedIDs {
	t.Helper()
	s, e := entropy.NewEmbeddedSequence(nil, nil)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
