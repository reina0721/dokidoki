package sqlite

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
)

func TestReviewPaginatesAcrossRestartAndClosedCursor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "delivery.db")
	ctx := t.Context()
	db, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	for _, q := range Schema() {
		if _, e := db.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	at := time.Now().UTC().Truncate(time.Millisecond)
	for i := 1; i <= 35; i++ {
		_, e := db.Exec(`INSERT INTO verification_delivery_receipts(id,kind,reserved_at,outcome,restoration,revision,open) VALUES(?,'general',?,'unknown','restored',2,1)`, fmt.Sprintf("%024x", i), at.UnixMilli())
		if e != nil {
			t.Fatal(e)
		}
	}
	l := Ledger{DB: &testDB{DB: db}}
	page, e := l.Pending(ctx, at, "")
	if e != nil || len(page) != 33 || page[0].ID != fmt.Sprintf("%024x", 1) {
		t.Fatal("first window", len(page), e)
	}
	cursor := page[31].ID
	if ok, e := l.Acknowledge(ctx, cursor, at, 2); !ok || e != nil {
		t.Fatal(ok, e)
	}
	if e := db.Close(); e != nil {
		t.Fatal(e)
	}
	ro, e := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if e != nil {
		t.Fatal(e)
	}
	defer ro.Close()
	l = Ledger{DB: &testDB{DB: ro}}
	page, e = l.Pending(ctx, at, cursor)
	if e != nil || len(page) != 3 || page[0].ID != fmt.Sprintf("%024x", 33) {
		t.Fatal("restart cursor", page, e)
	}
	if ok, e := l.Acknowledge(ctx, page[0].ID, at, 2); ok || e == nil {
		t.Fatal("reader acknowledged a receipt")
	}
	if _, e := l.Pending(ctx, at, "000000000000000000000000"); e == nil {
		t.Fatal("accepted zero cursor")
	}
}
func TestFailedRestorationCanPublishLaterEvidenceWithoutResending(t *testing.T) {
	db, r := setupDB(t)
	ctx := t.Context()
	at := time.Now().UTC().Truncate(time.Millisecond)
	in := reservation("prior")
	counts := func(c api.EmailChallenge, _ time.Time) (int, int, bool) { return c.Sends, c.Attempts, true }
	wall := func() time.Time { return at }
	first, e := r.ReserveCommitted(ctx, in, wall, counts)
	if e != nil {
		t.Fatal(e)
	}
	if e := first.Finish(ctx, "accepted"); e != nil {
		t.Fatal(e)
	}
	at = at.Add(time.Second)
	in.Code = "next"
	next, e := r.ReserveCommitted(ctx, in, wall, counts)
	if e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec(`CREATE TRIGGER fixture_hold_restore BEFORE UPDATE ON verification_email_challenges WHEN NEW.code='prior' BEGIN SELECT RAISE(ABORT,'fixture failure'); END`)
	if e != nil {
		t.Fatal(e)
	}
	ok, e := next.Restore(ctx)
	if ok || e == nil {
		t.Fatal("failed restoration reported success")
	}
	if err := next.Resolve(ctx, "rejected", ok, e); err != nil {
		t.Fatal(err)
	}
	l := Ledger{DB: db}
	items, e := l.Pending(ctx, at, "")
	if e != nil || len(items) != 1 || items[0].ID != next.ID || items[0].Restoration != "failed" || items[0].Revision != 2 {
		t.Fatal(items, e)
	}
	if ok, e := l.Acknowledge(ctx, next.ID, at, 2); !ok || e != nil {
		t.Fatal(ok, e)
	}
	if _, e := db.Exec("DROP TRIGGER fixture_hold_restore"); e != nil {
		t.Fatal(e)
	}
	ok, e = next.Restore(ctx)
	if !ok || e != nil {
		t.Fatal(ok, e)
	}
	if e := next.Resolve(ctx, "rejected", true, nil); e != nil {
		t.Fatal(e)
	}
	var restoration, code string
	var revision int64
	if e := db.QueryRow(`SELECT restoration,revision,(SELECT code FROM verification_email_challenges WHERE owner=?) FROM verification_delivery_receipts WHERE id=?`, in.Owner, next.ID).Scan(&restoration, &revision, &code); e != nil || restoration != "restored" || revision != 4 || code != "prior" {
		t.Fatal(restoration, revision, code, e)
	}
}
func reservation(code string) api.EmailReservationInput {
	return api.EmailReservationInput{Owner: "fixture", Email: "fixture@example.test", Purpose: "signup", Code: code}
}
