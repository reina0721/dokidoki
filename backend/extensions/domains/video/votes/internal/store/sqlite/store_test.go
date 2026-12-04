package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/ballot"
	_ "modernc.org/sqlite"
)

type connection struct{ r Runner }

func (c connection) Runner(context.Context) (Runner, error) { return c.r, nil }

type denied struct{}

func (denied) RequireJoined(context.Context) error { return errOutside }

var errOutside = errors.New("outside transaction")

func TestVoteReaderAndInspectorMeasureLiveDataAndMissingUniqueness(t *testing.T) {
	path := filepath.Join(t.TempDir(), "votes.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	run := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	readerDB, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer readerDB.Close()
	for _, ddl := range Schema() {
		run(ddl)
	}
	r := Reader{DB: connection{readerDB}}
	ctx := t.Context()
	run("INSERT INTO video_votes(direction,video_id,uid,uuid,invalid) VALUES(0,9,1,NULL,0),(0,9,1,'foreign',0),(0,9,2,'two',NULL),(0,9,3,'three',1),(1,9,1,NULL,0)")
	for _, tc := range []struct {
		uid, n     int64
		down, mine bool
	}{{1, 2, false, true}, {0, 2, false, false}, {2, 2, false, false}, {1, 1, true, true}} {
		n, mine, err := r.Direction(ctx, 9, tc.uid, tc.down)
		if err != nil || n != tc.n || mine != tc.mine {
			t.Fatal(tc, n, mine, err)
		}
	}
	f := Facts{Reader: r, Boundary: denied{}}
	if _, err := f.Activate(ctx, ballot.Owner{UUID: "one", UID: 1, Video: 9}, false, 10); !errors.Is(err, errOutside) {
		t.Fatal(err)
	}
	inspect := func() map[string]int64 {
		t.Helper()
		items, err := r.Inspect(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]int64{}
		for _, i := range items {
			if !i.Valid() {
				t.Fatal(i)
			}
			out[i.ID+"/"+i.Class] = i.Count
		}
		return out
	}
	before := inspect()
	if before["votes.up-identity/constraint.full-unique"] != 1 || before["votes.up-identity/data.documents"] != 4 || before["votes.down-video/data.documents"] != 1 {
		t.Fatal(before)
	}
	q := "INSERT INTO video_votes(direction,video_id,uid,invalid) VALUES(0,9,1,0)"
	if _, err := db.Exec(q); err == nil {
		t.Fatal("multiple null-owner rows accepted")
	}
	run("DROP INDEX vote_identity")
	run(q)
	run("DROP INDEX vote_actor")
	run("CREATE INDEX vote_actor ON video_votes(uid)")
	after := inspect()
	if after["votes.up-identity/data.scalar-duplicate-groups"] != 1 || after["votes.up-identity/data.scalar-excess-documents"] != 1 || after["votes.up-identity/index.missing-definition"] != 1 || after["votes.up-actor/index.incompatible-definition"] != 1 || after["votes.down-identity/data.scalar-duplicate-groups"] != 0 {
		t.Fatal(after)
	}
}
