package indexrepair

import (
	"context"
	"database/sql"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexworker"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"testing"
	"time"
)

type truth struct{ h *host }

func (s truth) ReadAuthoritative(ctx context.Context, id int64) (api.IndexSource, bool, error) {
	if e := s.h.RequireJoined(ctx); e != nil {
		return api.IndexSource{}, false, e
	}
	r, e := s.h.Runner(ctx)
	if e != nil {
		return api.IndexSource{}, false, e
	}
	var pending bool
	e = r.QueryRowContext(ctx, "SELECT json_extract(doc_json,'$.pendingReview') FROM videos WHERE kvid=?", id).Scan(&pending)
	if errors.Is(e, sql.ErrNoRows) {
		return api.IndexSource{}, false, nil
	}
	return api.IndexSource{}, !pending, e
}

type endpoint struct {
	h         *host
	put       func() error
	published bool
}

func (e *endpoint) Enabled() bool { return true }
func (e *endpoint) Publish(ctx context.Context, _ publication.Projection) error {
	v, err := e.h.View(ctx)
	if err != nil || v != transaction.Public {
		return errors.New("external publish held a transaction")
	}
	if e.put != nil {
		if err = e.put(); err != nil {
			return err
		}
	}
	e.published = true
	return nil
}
func (e *endpoint) Delete(ctx context.Context, _ int64) error {
	v, err := e.h.View(ctx)
	if err != nil || v != transaction.Public {
		return errors.New("external delete held a transaction")
	}
	e.published = false
	return nil
}
func TestSQLiteLatePublishCannotSettleAfterNewerDeletion(t *testing.T) {
	h, l := fixture(t)
	ctx := t.Context()
	if _, e := h.db.Exec(`INSERT INTO videos VALUES(7,'{"pendingReview":false,"videoId":7}')`); e != nil {
		t.Fatal(e)
	}
	if e := l.Enroll(ctx, 7); e != nil {
		t.Fatal(e)
	}
	c, ok, e := l.Claim(ctx)
	if !ok || e != nil {
		t.Fatal(c, e)
	}
	remote := &endpoint{h: h}
	remote.put = func() error {
		return h.OwnCommit(ctx, func(tx context.Context) error {
			g, e := l.BeginReview(tx, 7, api.ReviewIntent{OperationID: "new-delete", Change: api.Remove})
			if e != nil {
				return e
			}
			r, e := h.Runner(tx)
			if e != nil {
				return e
			}
			if _, e = r.ExecContext(tx, "DELETE FROM videos WHERE kvid=7"); e != nil {
				return e
			}
			return l.ConfirmReview(tx, 7, g)
		})
	}
	restorer := indexworker.ProjectionRestorer{Truth: truth{h}, Boundary: h, Index: remote}
	if e = indexworker.Attempt(ctx, c, time.Second, l, restorer); e != nil {
		t.Fatal(e)
	}
	st, e := l.Stats(ctx)
	if e != nil || st.Waiting != 1 || st.Clean != 0 || !remote.published {
		t.Fatal(st, remote.published, e)
	}
	if _, e = h.db.Exec("UPDATE video_index_repairs SET due_ms=0"); e != nil {
		t.Fatal(e)
	}
	next, ok, e := l.Claim(ctx)
	if e != nil || !ok || next.Generation <= c.Generation {
		t.Fatal(next, e)
	}
	if e = indexworker.Attempt(ctx, next, time.Second, l, restorer); e != nil {
		t.Fatal(e)
	}
	st, e = l.Stats(ctx)
	if e != nil || st.Clean != 1 || remote.published {
		t.Fatal(st, remote.published, e)
	}
}
func TestSQLiteReadOnlyStatusAndManualCannotReplay(t *testing.T) {
	h, l := fixture(t)
	ctx := t.Context()
	if _, e := h.db.Exec("INSERT INTO video_index_repairs(kvid,generation,state,attempts,reason) VALUES(4,1,'manual',8,'private')"); e != nil {
		t.Fatal(e)
	}
	var seq int
	var name, path string
	if e := h.db.QueryRow("PRAGMA database_list").Scan(&seq, &name, &path); e != nil {
		t.Fatal(e)
	}
	ro, e := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=query_only(1)")
	if e != nil {
		t.Fatal(e)
	}
	defer ro.Close()
	reader := &host{db: ro}
	read := Ledger{DB: reader, Boundary: reader, Cfg: l.Cfg}
	stats, e := read.Stats(ctx)
	if e != nil || stats.Manual != 1 {
		t.Fatal(stats, e)
	}
	items, e := read.Manual(ctx, 0)
	if e != nil || len(items) != 1 || items[0].Reason != "unknown" {
		t.Fatal(items, e)
	}
	if changed, e := read.Replay(ctx, 4); e == nil || changed {
		t.Fatal("read-only file replayed", e)
	}
	var state string
	var gen int64
	if e := h.db.QueryRow("SELECT state,generation FROM video_index_repairs WHERE kvid=4").Scan(&state, &gen); e != nil || state != "manual" || gen != 1 {
		t.Fatal(state, gen, e)
	}
}
