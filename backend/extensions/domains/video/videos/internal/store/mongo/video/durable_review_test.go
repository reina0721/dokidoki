package persistence_test

import (
	"bytes"
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexworker"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/mongo/indexrepair"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Interrupts exactly after a production boundary; all Mongo writes and fences
// are real. No test hooks are included in the release.
type observedIntents struct {
	indexrepair.Review
	marked       []int64
	confirmed    []int64
	beforeIntent func() error
}

func (o *observedIntents) BeginReview(ctx context.Context, id int64, in api.ReviewIntent) (int64, error) {
	if o.beforeIntent != nil {
		if err := o.beforeIntent(); err != nil {
			return 0, err
		}
	}
	g, err := o.Review.BeginReview(ctx, id, in)
	if err == nil {
		o.marked = append(o.marked, g)
	}
	return g, err
}
func (o *observedIntents) ConfirmReview(ctx context.Context, id, g int64) error {
	err := o.Review.ConfirmReview(ctx, id, g)
	if err == nil {
		o.confirmed = append(o.confirmed, g)
	}
	return err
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
	writes  publication.Writer
	journal *observedIntents
}

func durable(t *testing.T, published bool) durableFixture {
	t.Helper()
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	a := mongoadapters.ForDatabase(db)
	journal := &observedIntents{Review: indexrepair.Review{Ledger: indexrepair.New(a, indexrepair.Settings{Hold: time.Millisecond, Lease: 5 * time.Second}), Boundary: scope{a}}}
	if err := journal.PrepareStorage(ctx); err != nil {
		t.Fatal(err)
	}
	row := bson.M{"videoId": int64(7), "uploaderUUID": "owner", "title": "song", "pendingReview": !published, "legacy": "preserve"}
	if _, err := db.Collection("videos").InsertOne(ctx, row); err != nil {
		t.Fatal(err)
	}
	w := writerFor(t, db)
	w.Intents = journal
	return durableFixture{ctx, db, w, journal}
}
func (f durableFixture) service(index recordedIndex) publication.Service {
	return publication.Service{Writes: f.writes, Index: index, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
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
	for _, send := range []bool{false, true} {
		f := durable(t, false)
		plan, err := f.writes.PrepareModeration(f.ctx, 7, 6, "current", api.Approve)
		if err != nil || plan.Generation != 1 || plan.OperationID == "" {
			t.Fatal(plan, err)
		}
		remote := send
		if state, g := f.state(t); state != "waiting" || g != 1 || !f.pending(t) {
			t.Fatal(state, g)
		}
		// Restart the reader with a new writer. Recovery projects committed truth only.
		restarted := writerFor(t, f.db)
		restore := indexworker.ProjectionRestorer{Truth: restarted, Boundary: restarted.Boundary, Index: recordedIndex{func(ctx context.Context, _ int64, published bool) error {
			if mongo.SessionFromContext(ctx) != nil {
				t.Fatal("outbound in transaction")
			}
			remote = published
			return nil
		}}}
		if err := restore.RestoreIndex(f.ctx, 7, func(tx context.Context) error { return f.journal.Fence(tx, 7) }); err != nil || remote {
			t.Fatal(err, remote)
		}
	}
}

type retryFinalize struct {
	api.Records
	calls int
}

func (r *retryFinalize) FinalizeReview(ctx context.Context, id int64, p api.ReviewProof, c api.Change, uid int64, actor string, now time.Time) (bool, error) {
	r.calls++
	if r.calls == 1 {
		return false, mongo.CommandError{Code: 112, Message: "synthetic write conflict", Labels: []string{"TransientTransactionError"}}
	}
	return r.Records.FinalizeReview(ctx, id, p, c, uid, actor, now)
}
func TestTransactionRetryDoesNotRepeatProjection(t *testing.T) {
	f := durable(t, false)
	retry := &retryFinalize{Records: f.writes.Records}
	f.writes.Records = retry
	calls := 0
	service := f.service(recordedIndex{func(ctx context.Context, _ int64, publish bool) error {
		calls++
		if mongo.SessionFromContext(ctx) != nil || !publish || !f.pending(t) {
			t.Fatal("not a detached precommit publication")
		}
		return nil
	}})
	r := service.Review(f.ctx, 6, "current", 7, false)
	state, g := f.state(t)
	if r.State != publication.Reviewed || calls != 1 || retry.calls != 2 || state != "clean" || g != 1 {
		t.Fatal(r, calls, retry.calls, state, g)
	}
}
func TestOuterTransactionRejectedBeforeProjection(t *testing.T) {
	f := durable(t, false)
	s := f.service(recordedIndex{func(context.Context, int64, bool) error { t.Fatal("joined caller sent a publish"); return nil }})
	rollback := errors.New("caller rollback")
	err := f.writes.Boundary.OwnCommit(f.ctx, func(tx context.Context) error {
		r := s.Review(tx, 6, "current", 7, false)
		if r.State != publication.ReviewFailed || !errors.Is(r.Err, transaction.ErrAlreadyJoined) {
			t.Fatal(r)
		}
		return rollback
	})
	state, g := f.state(t)
	if !errors.Is(err, rollback) || !f.pending(t) || state != "" || g != 0 {
		t.Fatal(err, state, g)
	}
}
func TestLostCommitAcknowledgementKeepsReceiptAfterImmediateTruthRead(t *testing.T) {
	for _, remove := range []bool{false, true} {
		f := durable(t, remove)
		req, cancel := context.WithCancel(f.ctx)
		defer cancel()
		f.writes.Boundary = &unknownCommit{Boundary: f.writes.Boundary, cancel: cancel}
		remote := remove
		calls := 0
		s := f.service(recordedIndex{func(ctx context.Context, id int64, publish bool) error { calls++; remote = publish; return nil }})
		r := s.Review(req, 6, "current", 7, remove)
		state, g := f.state(t)
		if r.State == publication.Reviewed || r.Decision != audit.Unconfirmed || !errors.Is(r.Err, publication.ErrReviewReceiptFound) || remote == remove || calls != 2 || state != "waiting" || g != 2 {
			t.Fatal(r, calls, state, g)
		}
		var receipt struct{ Operation string }
		if err := f.db.Collection("video-index-fences").FindOne(f.ctx, bson.M{"_id": "review/7/1"}).Decode(&receipt); err != nil || receipt.Operation == "" {
			t.Fatal(receipt, err)
		}
		if committed, err := f.journal.ReviewCommitted(f.ctx, 7, 1, receipt.Operation); err != nil || !committed {
			t.Fatal(committed, err)
		}
		if committed, err := f.journal.ReviewCommitted(f.ctx, 7, g, receipt.Operation); err != nil || committed {
			t.Fatal("older review receipt matched later generation", committed, err)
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
		restorer := indexworker.ProjectionRestorer{Truth: f.writes, Boundary: f.writes.Boundary, Index: s.Index}
		return restorer.RestoreIndex(f.ctx, c.ID, func(tx context.Context) error {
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

func TestArchivePreservesUnindexableLegacyPayload(t *testing.T) {
	f := durable(t, true)
	live := f.db.Collection("videos")
	extra := bson.D{{Key: "z", Value: bson.Binary{Subtype: 128, Data: []byte{1, 2, 3}}}, {Key: "a", Value: nil}}
	filter := bson.M{"videoId": int64(7)}
	if _, err := live.UpdateOne(f.ctx, filter, bson.M{"$set": bson.M{"videoTagList": bson.A{math.NaN()}, "vendorExtras": extra}}); err != nil {
		t.Fatal(err)
	}
	before, err := live.FindOne(f.ctx, filter).Raw()
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	s := f.service(recordedIndex{func(ctx context.Context, id int64, publish bool) error {
		calls++
		if publish || id != 7 {
			t.Fatal(id, publish)
		}
		return nil
	}})
	r := s.Review(f.ctx, 6, "current", 7, true)
	if r.State != publication.Reviewed || calls != 1 {
		t.Fatal(r, calls)
	}
	after, err := f.db.Collection("removed-videos").FindOne(f.ctx, filter).Raw()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"_id", "videoTagList", "vendorExtras"} {
		a, b := before.Lookup(name), after.Lookup(name)
		if a.Type != b.Type || !bytes.Equal(a.Value, b.Value) {
			t.Fatal("archive changed", name)
		}
	}
}
