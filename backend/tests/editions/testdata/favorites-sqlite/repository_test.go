package sqlite_test

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	adapter "github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/adapters/sqlite"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
	sqlitehost "github.com/reina0721/dokidoki/backend/extensions/system/sqlite"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type units []host.Unit

func (u *units) Add(v host.Unit) error { *u = append(*u, v); return nil }

func openFolders(t *testing.T, path string) (sqlitehost.Outputs, api.Repository) {
	t.Helper()
	setups := sqlitehost.NewSetups()
	if err := adapter.RegisterSetup(setups); err != nil {
		t.Fatal(err)
	}
	var units units
	out, err := sqlitehost.Bind(sqlitehost.Inputs{Units: &units, Settings: sqlitehost.Settings{Path: path, Mode: "writer"}, Setups: setups})
	if err != nil {
		t.Fatal(err)
	}
	app, err := host.New(host.Plan{Units: units}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err = app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	})
	folders, err := adapter.BindRepository(adapter.StoreInputs{Database: out.Database, Transactions: out.Transactor, Boundary: out.Boundary})
	if err != nil {
		t.Fatal(err)
	}
	return out, folders
}

func TestSQLiteFavoritesProjectsLegacyPresenceAndOrderedEditors(t *testing.T) {
	ctx := t.Context()
	out, repo := openFolders(t, filepath.Join(t.TempDir(), "favorites.db"))
	db, err := out.Database.Runner(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`INSERT INTO favorites(wire_id,favorites_id,creator,cover_json,editors_state,title_null,visibility) VALUES('9007199254740993',14,7,'null','array',1,'9007199254740993')`,
		`INSERT INTO favorites_editors(folder_row,ordinal,editor_json) VALUES(1,1,'9007199254740993'),(1,0,'"member"'),(1,2,'null')`,
		`INSERT INTO favorites(wire_id,favorites_id,creator) VALUES('"other"',17,3)`,
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	negativeZero := math.Copysign(0, -1)
	if _, err := repo.Save(ctx, api.NewFolder{Title: "signed zero", Creator: 2, Visibility: &negativeZero}); err != nil {
		t.Fatal(err)
	}
	visible, err := repo.Folders(ctx, 2)
	if err != nil || len(visible) != 1 || string(visible[0].Visibility) != "-0" {
		t.Fatal("visibility sign lost on round trip", visible, err)
	}
	rows, err := repo.Folders(ctx, 7)
	if err != nil || len(rows) != 1 {
		t.Fatal("legacy row", rows, err)
	}
	f := rows[0]
	if string(f.ID) != "9007199254740993" || string(f.Visibility) != "9007199254740993" || string(f.Cover) != "null" || string(f.Title) != "null" || f.Bio != nil || f.Opened != nil || string(f.Editors) != `["member",9007199254740993,null]` || f.Revision != nil || f.Created != nil || f.Edited != nil {
		t.Fatalf("unexpected legacy projection: %+v", f)
	}
	empty, err := repo.Folders(ctx, 99)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatal("empty projection", empty, err)
	}
}

func TestSQLiteFavoritesTransactionAndSequence(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "favorites.db")
	out, repo := openFolders(t, path)
	second, peer := openFolders(t, path)
	db, err := out.Database.Runner(ctx)
	if err != nil {
		t.Fatal(err)
	}
	run := func(stmt string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	run(`INSERT INTO favorites(wire_id,favorites_id,creator,title) VALUES('"older"',22,9,'other')`)
	input := api.NewFolder{Title: "saved", Creator: 7, At: 101, Cover: api.OptionalText{Present: true}}
	sentinel := errors.New("roll back outer work")
	err = out.Transactor.Within(ctx, func(tx context.Context) error {
		f, err := repo.Save(tx, input)
		if err != nil {
			return err
		}
		if string(f.Number) != "23" {
			t.Fatalf("wrong folder number inside transaction: %s", f.Number)
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	// Miswiring the boundary from the peer, even for the same file, must
	// fail before the counter is allocated.
	miswired, err := adapter.BindRepository(adapter.StoreInputs{Database: out.Database, Transactions: out.Transactor, Boundary: second.Boundary})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := miswired.Save(ctx, input); !errors.Is(err, transaction.ErrForeignOwner) {
		t.Fatalf("foreign owner: %v", err)
	}
	count := func(table string, want int) {
		t.Helper()
		var n int
		query := map[string]string{"folders": "SELECT count(*) FROM favorites", "counter": "SELECT count(*) FROM favorites_sequence"}[table]
		if err := db.QueryRowContext(ctx, query).Scan(&n); err != nil || n != want {
			t.Fatalf("%s count %d, want %d: %v", table, n, want, err)
		}
	}
	count("folders", 1)
	count("counter", 0)
	run(`CREATE TRIGGER reject_folder BEFORE INSERT ON favorites BEGIN SELECT RAISE(ABORT,'fixture rejection'); END`)
	if f, err := repo.Save(ctx, input); err == nil || f != nil {
		t.Fatal("aborted insert returned a folder")
	}
	count("folders", 1)
	count("counter", 0)
	run(`DROP TRIGGER reject_folder`)
	f, err := repo.Save(ctx, input)
	if err != nil || string(f.Number) != "23" || string(f.Cover) != "null" || f.Bio != nil || string(f.Editors) != "[]" || string(f.Revision) != "0" || string(f.Visibility) != "-1" {
		t.Fatal("restored sequence or creation shape", f, err)
	}
	run(`UPDATE favorites_sequence SET value=73 WHERE singleton=1`)
	type saved struct {
		number int
		err    error
	}
	results := make(chan saved, 6)
	for i := range 6 {
		active := repo
		if i%2 != 0 {
			active = peer
		}
		go func() {
			f, err := active.Save(ctx, input)
			n := 0
			if err == nil {
				n, err = strconv.Atoi(string(f.Number))
			}
			results <- saved{n, err}
		}()
	}
	var numbers []int
	for range 6 {
		r := <-results
		if r.err != nil {
			t.Error(r.err)
			continue
		}
		numbers = append(numbers, r.number)
	}
	slices.Sort(numbers)
	if !slices.Equal(numbers, []int{74, 75, 76, 77, 78, 79}) {
		t.Fatal("concurrent folder numbers", numbers)
	}
	count("folders", 8)
}
