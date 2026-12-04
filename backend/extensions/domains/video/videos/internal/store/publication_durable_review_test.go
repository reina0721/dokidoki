package store_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/indexrepair"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Interrupts exactly after a production boundary; all Mongo writes and fences
// are real. No test hooks are included in the release.
type observedIntents struct {
	*indexrepair.Ledger
	marked        []int64
	confirmed     []int64
	afterIntent   func()
	beforeIntent  func() error
	beforeConfirm func()
}

func (o *observedIntents) Intent(ctx context.Context, id int64) (int64, error) {
	if mongo.SessionFromContext(ctx) != nil {
		return 0, errors.New("intent received uncommitted session")
	}
	if o.beforeIntent != nil {
		if err := o.beforeIntent(); err != nil {
			return 0, err
		}
	}
	g, err := o.Ledger.Intent(ctx, id)
	if err == nil {
		o.marked = append(o.marked, g)
		if o.afterIntent != nil {
			o.afterIntent()
		}
	}
	return g, err
}
func (o *observedIntents) Confirm(ctx context.Context, id, gen int64) (bool, error) {
	if o.beforeConfirm != nil {
		o.beforeConfirm()
	}
	o.confirmed = append(o.confirmed, gen)
	return o.Ledger.Confirm(ctx, id, gen)
}

type recordedIndex struct {
	write func(context.Context, int64, bool) error
}

func (i recordedIndex) Enabled() bool { return true }
func (i recordedIndex) Publish(ctx context.Context, p publication.Projection) error {
	return i.write(ctx, p.VideoID, true)
}
func (i recordedIndex) Delete(ctx context.Context, id int64) error { return i.write(ctx, id, false) }

type durableFixture struct {
	ctx     context.Context
	db      *mongo.Database
	writes  persistence.Writer
	journal *observedIntents
}

func durable(t *testing.T, published bool) durableFixture {
	t.Helper()
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	a := mongoadapters.ForDatabase(db)
	journal := &observedIntents{Ledger: indexrepair.New(a.Connection(), indexrepair.Settings{Hold: time.Millisecond, Lease: 5 * time.Second})}
	if err := journal.PrepareStorage(ctx); err != nil {
		t.Fatal(err)
	}
	row := bson.M{"videoId": int64(7), "uploaderUUID": "owner", "title": "song", "pendingReview": !published, "legacy": "preserve"}
	if _, err := db.Collection("videos").InsertOne(ctx, row); err != nil {
		t.Fatal(err)
	}
	w := persistence.Writer{DB: a.Connection(), Docs: a, Tx: a, Accounts: reviewAccount{}, Profiles: reviewAccount{}}
	return durableFixture{ctx, db, w, journal}
}
func (f durableFixture) service(index recordedIndex) publication.Service {
	return publication.Service{Writes: f.writes, Index: index, Intents: f.journal, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}
func (f durableFixture) state(t *testing.T) (string, int64) {
	t.Helper()
	var row struct {
		State      string
		Generation int64
	}
	err := f.db.Collection("video-index-repairs").FindOne(f.ctx, bson.M{"_id": int64(7)}).Decode(&row)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return row.State, row.Generation
}
func (f durableFixture) pending(t *testing.T) bool {
	t.Helper()
	var row struct {
		Pending bool `bson:"pendingReview"`
	}
	if err := f.db.Collection("videos").FindOne(f.ctx, bson.M{"videoId": 7}).Decode(&row); err != nil {
		t.Fatal(err)
	}
	return row.Pending
}

func TestIndexWriteRequiresActorVideoAndDurableAcknowledgement(t *testing.T) {
	f := durable(t, false)
	calls := 0
	s := f.service(recordedIndex{func(context.Context, int64, bool) error { calls++; return nil }})
	for _, tc := range []struct {
		token  string
		id     float64
		remove bool
		want   publication.ReviewState
	}{
		{"expired", 7, false, publication.ActorMissing},
		{"current", 8, false, publication.VideoMissing},
		{"current", 7, true, publication.VideoMissing},
	} {
		r := s.Review(f.ctx, 6, tc.token, tc.id, tc.remove)
		if r.State != tc.want {
			t.Fatal("original rejection changed", r)
		}
	}
	f.journal.beforeIntent = func() error { return errors.New("private fixture marker") }
	r := s.Review(f.ctx, 6, "current", 7, false)
	if r.State != publication.ReviewFailed || calls != 0 || len(f.journal.marked) != 0 || !f.pending(t) {
		t.Fatal("failed intent allowed an index/transaction write", r)
	}
	if state, _ := f.state(t); state != "" {
		t.Fatal("unexpected recovery state")
	}
	if n, e := f.db.Collection("video-index-fences").CountDocuments(f.ctx, bson.D{}); e != nil || n != 0 {
		t.Fatal("failed change committed a fence")
	}
}

func TestDurableIntentSurvivesBothProcessExitWindows(t *testing.T) {
	for _, stop := range []string{"before remote", "after remote"} {
		t.Run(stop, func(t *testing.T) {
			f := durable(t, false)
			crash := new(int)
			remote := false
			if stop == "before remote" {
				f.journal.afterIntent = func() { panic(crash) }
			}
			s := f.service(recordedIndex{func(ctx context.Context, _ int64, publish bool) error {
				if state, g := f.state(t); state != "waiting" || g != 1 || !f.pending(t) || mongo.SessionFromContext(ctx) == nil {
					t.Fatal("ES preceded independent durable intent or transaction committed early")
				}
				remote = publish
				if stop == "after remote" {
					panic(crash)
				}
				return nil
			}})
			func() {
				defer func() {
					if recover() != crash {
						t.Error("unexpected termination edge")
					}
				}()
				_ = s.Review(f.ctx, 6, "current", 7, false)
			}()
			if state, g := f.state(t); state != "waiting" || g != 1 || !f.pending(t) || remote != (stop == "after remote") || len(f.journal.confirmed) != 0 {
				t.Fatal("lost crash window")
			}
			// A fresh domain service reads committed state after the interrupted writer.
			repaired := 0
			s = f.service(recordedIndex{func(ctx context.Context, id int64, publish bool) error { repaired++; remote = publish; return nil }})
			if err := s.RestoreIndex(f.ctx, 7, func(tx context.Context) error { return f.journal.Fence(tx, 7) }); err != nil || remote || repaired != 1 {
				t.Fatal("fresh authoritative recovery failed", err)
			}
		})
	}
}

func TestTransactionRetryUsesFreshIntentAndConfirmsCommittedGeneration(t *testing.T) {
	f := durable(t, false)
	calls := 0
	s := f.service(recordedIndex{func(ctx context.Context, _ int64, publish bool) error {
		calls++
		state, g := f.state(t)
		if state != "waiting" || g != int64(calls) || !publish || !f.pending(t) {
			t.Fatal("outbound attempt reused stale or uncommitted generation")
		}
		if calls == 1 {
			return mongo.CommandError{Code: 112, Message: "fixture retry", Labels: []string{"TransientTransactionError"}}
		}
		return nil
	}})
	f.journal.beforeConfirm = func() {
		if f.pending(t) {
			t.Error("confirmed an uncommitted change")
		}
	}
	r := s.Review(f.ctx, 6, "current", 7, false)
	state, g := f.state(t)
	if r.State != publication.Reviewed || calls != 2 || len(f.journal.confirmed) != 1 || f.journal.confirmed[0] != 2 || state != "clean" || g != 2 {
		t.Fatal("retry/commit projection", r, calls, state, g)
	}
}

func TestEmbeddingOuterTransactionCannotConfirmBeforeCallerCommits(t *testing.T) {
	f := durable(t, false)
	remote := false
	s := f.service(recordedIndex{func(_ context.Context, _ int64, publish bool) error { remote = publish; return nil }})
	rollback := errors.New("external caller chooses rollback")
	err := f.writes.Tx.Within(f.ctx, func(tx context.Context) error {
		r := s.Review(tx, 6, "current", 7, false)
		state, g := f.state(t)
		if r.State != publication.Reviewed || !remote || !f.pending(t) || state != "waiting" || g != 1 || len(f.journal.confirmed) != 0 {
			t.Fatal("premature acknowledgement in caller transaction")
		}
		return rollback
	})
	if !errors.Is(err, rollback) || !f.pending(t) {
		t.Fatal("caller could not roll back")
	}
	if err := s.RestoreIndex(f.ctx, 7, func(tx context.Context) error { return f.journal.Fence(tx, 7) }); err != nil || remote {
		t.Fatal("outer rollback could not be repaired")
	}
}

func TestLostCommitAcknowledgementKeepsReceiptAfterImmediateTruthRead(t *testing.T) {
	for _, remove := range []bool{false, true} {
		f := durable(t, remove)
		req, cancel := context.WithCancel(f.ctx)
		f.writes.Tx = &unknownCommit{tx: f.writes.Tx, first: true, cancel: cancel}
		calls := 0
		remote := remove
		s := f.service(recordedIndex{func(_ context.Context, _ int64, publish bool) error { calls++; remote = publish; return nil }})
		r := s.Review(req, 6, "current", 7, remove)
		cancel()
		state, g := f.state(t)
		if r.State == publication.Reviewed || r.Decision != audit.Unconfirmed || remote == remove || calls != 2 || state != "waiting" || g != 1 || len(f.journal.confirmed) != 0 {
			t.Fatal("unknown commit should reread truth and preserve recovery", r, calls, state, g)
		}
	}
}

func TestLateRemoteWriteIsCorrectedAfterNewerDeletionAndTombstoneRecheck(t *testing.T) {
	f := durable(t, false)
	var remote atomic.Bool
	var calls atomic.Int32
	late := make(chan struct{})
	allowLate := sync.OnceFunc(func() { close(late) })
	applied := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		first := calls.Add(1) == 1
		if first {
			// This remote has accepted the PUT. It can finish after the caller's
			// timeout and after newer acknowledged HTTP operations.
			select {
			case <-late:
			case <-f.ctx.Done():
				return
			}
		}
		remote.Store(r.Method == http.MethodPut)
		if first {
			close(applied)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	defer allowLate()
	client := upstream.Client()
	client.Timeout = 200 * time.Millisecond
	s := f.service(recordedIndex{func(ctx context.Context, _ int64, publish bool) error {
		method := http.MethodDelete
		if publish {
			method = http.MethodPut
		}
		req, err := http.NewRequestWithContext(ctx, method, upstream.URL, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			return errors.New("unconfirmed fixture write")
		}
		return nil
	}})
	old := s.Review(f.ctx, 6, "current", 7, false)
	if old.State == publication.Reviewed || !f.pending(t) || remote.Load() || calls.Load() != 2 {
		t.Fatal("first unknown write or immediate compensation changed")
	}
	claim := func() indexrepair.Claim {
		t.Helper()
		for {
			c, ok, err := f.journal.Claim(f.ctx)
			if err != nil {
				t.Fatal(err)
			}
			if ok {
				return c
			}
			select {
			case <-f.ctx.Done():
				t.Fatal("claim not available")
			case <-time.After(time.Millisecond):
			}
		}
	}
	first := claim()
	if r := s.Review(f.ctx, 6, "current", 7, false); r.State != publication.Reviewed || !remote.Load() {
		t.Fatal("new approval failed")
	}
	if r := s.Review(f.ctx, 6, "current", 7, true); r.State != publication.Reviewed || remote.Load() {
		t.Fatal("new deletion failed")
	}
	stale := errors.New("fixture claim lost")
	run := func(c indexrepair.Claim) error {
		return s.RestoreIndex(f.ctx, c.ID, func(tx context.Context) error {
			if err := f.journal.Fence(tx, c.ID); err != nil {
				return err
			}
			ok, err := f.journal.Owns(tx, c)
			if err != nil {
				return err
			}
			if !ok {
				return stale
			}
			return nil
		})
	}
	before := calls.Load()
	if err := run(first); !errors.Is(err, stale) || calls.Load() != before {
		t.Fatal("stale worker sent a write for a missing video", err)
	}
	if ok, err := f.journal.Finish(f.ctx, first); err != nil || ok {
		t.Fatal("old worker cleared newer work")
	}
	allowLate()
	select {
	case <-applied:
	case <-f.ctx.Done():
		t.Fatal("old remote never finished")
	}
	if !remote.Load() {
		t.Fatal("fixture failed to reproduce late publication")
	}
	// The persistent clean row is discoverable after deletion of the source.
	// Inventory may re-enroll this key even when the live collection is empty.
	state, oldGen := f.state(t)
	if state != "clean" {
		t.Fatal("expected newer known completion")
	}
	if err := f.journal.Enroll(f.ctx, 7); err != nil {
		t.Fatal(err)
	}
	last := claim()
	if last.Generation <= oldGen {
		t.Fatal("inventory reused old generation")
	}
	if err := run(last); err != nil {
		t.Fatal(err)
	}
	if ok, err := f.journal.Finish(f.ctx, last); err != nil || !ok {
		t.Fatal("repair was not confirmed")
	}
	n, err := f.db.Collection("removed-videos").CountDocuments(f.ctx, bson.M{"videoId": 7, "legacy": "preserve"})
	if err != nil || n != 1 || remote.Load() {
		t.Fatal("late write or archive diverged")
	}
}
