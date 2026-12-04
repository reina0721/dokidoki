package acceptance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexworker"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/mongo/indexrepair"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type index struct {
	mu        sync.Mutex
	fail      bool
	published map[int64]bool
}

func (s *index) Enabled() bool { return true }
func (s *index) change(id int64, publish bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return errors.New("upstream unavailable")
	}
	s.published[id] = publish
	return nil
}
func (s *index) Publish(_ context.Context, p publication.Projection) error {
	return s.change(p.VideoID, true)
}
func (s *index) Delete(_ context.Context, id int64) error { return s.change(id, false) }

func waitStats(t *testing.T, ctx context.Context, l *indexrepair.Ledger, want func(indexrepair.Stats) bool) {
	t.Helper()
	timer := time.NewTicker(10 * time.Millisecond)
	defer timer.Stop()
	for {
		stats, err := l.Stats(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if want(stats) {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal(stats, ctx.Err())
		case <-timer.C:
		}
	}
}

func TestRealHostRetriesToManualAndReplayClearsBacklog(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 12*time.Second)
	a := mongoadapters.ForDatabase(db)
	l := indexrepair.New(a, indexrepair.Settings{Lease: 2 * time.Second, Backoff: 10 * time.Millisecond, MaxBackoff: 20 * time.Millisecond, MaxAttempts: 2})
	if _, err := db.Collection("videos").InsertMany(ctx, []any{bson.M{"videoId": 1, "pendingReview": false}, bson.M{"videoId": 2, "pendingReview": true}}); err != nil {
		t.Fatal(err)
	}
	remote := &index{fail: true, published: map[int64]bool{2: true, 3: true}}
	svc := indexworker.ProjectionRestorer{Truth: fixtureTruth{a}, Boundary: fixtureBoundary{Database: a}, Index: remote}
	u, err := indexworker.Unit(indexworker.Settings{Poll: 10 * time.Millisecond, AttemptTimeout: time.Second, InventoryInterval: time.Hour}, l, svc, indexrepair.Inventory{DB: a, Work: l}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{1, 2, 3} {
		if err := l.Enroll(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	app, err := host.New(host.Plan{Units: []host.Unit{u}}, host.Options{ShutdownTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := app.Stop(ctx); err != nil {
			t.Error(err)
		}
	}()
	waitStats(t, ctx, l, func(s indexrepair.Stats) bool { return s.Manual == 3 && s.Running+s.Waiting == 0 })
	n, err := db.Collection(indexrepair.WorkCollection).CountDocuments(ctx, bson.M{"reason": "upstream", "attempts": 2})
	if err != nil || n != 3 {
		t.Fatal(n, err)
	}
	remote.mu.Lock()
	remote.fail = false
	remote.mu.Unlock()
	var out bytes.Buffer
	runOps := func(s indexworker.OpsSettings) report {
		t.Helper()
		out.Reset()
		ops, err := indexworker.Ops(s, l, indexrepair.Inventory{DB: a, Work: l}, &out)
		if err != nil {
			t.Fatal(err)
		}
		if err = ops.Start(ctx, nil, nil); err != nil {
			t.Fatal(err)
		}
		var r report
		if err = json.Unmarshal(out.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	manual := runOps(indexworker.OpsSettings{Action: "manual"})
	if manual.Manual == nil || len(manual.Manual.Items) != 3 {
		t.Fatal(manual)
	}
	for _, item := range manual.Manual.Items {
		if item.Reason != "upstream" || item.Attempts != 2 {
			t.Fatal(item)
		}
		r := runOps(indexworker.OpsSettings{Action: "replay", ID: item.ID})
		if r.Replayed == nil || !*r.Replayed {
			t.Fatal(r)
		}
	}
	waitStats(t, ctx, l, func(s indexrepair.Stats) bool { return s.Clean == 3 && s.Manual+s.Running+s.Waiting == 0 })
	remote.mu.Lock()
	defer remote.mu.Unlock()
	if !remote.published[1] || remote.published[2] || remote.published[3] {
		t.Fatal(remote.published)
	}
}

func TestPeriodicInventoryRepairsUnregisteredAndLateEffects(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 10*time.Second)
	a := mongoadapters.ForDatabase(db)
	l := indexrepair.New(a, indexrepair.Settings{Lease: 2 * time.Second})
	if _, err := db.Collection("removed-videos").InsertOne(ctx, bson.M{"videoId": 71}); err != nil {
		t.Fatal(err)
	}
	remote := &index{published: map[int64]bool{71: true}}
	svc := indexworker.ProjectionRestorer{Truth: fixtureTruth{a}, Boundary: fixtureBoundary{Database: a}, Index: remote}
	u, err := indexworker.Unit(indexworker.Settings{Poll: time.Millisecond * 5, AttemptTimeout: time.Second, InventoryInterval: time.Millisecond * 25}, l, svc, indexrepair.Inventory{DB: a, Work: l}, nil)
	if err != nil {
		t.Fatal(err)
	}
	app, err := host.New(host.Plan{Units: []host.Unit{u}}, host.Options{ShutdownTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err = app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := app.Stop(ctx); err != nil {
			t.Error(err)
		}
	}()
	waitMissing := func() {
		t.Helper()
		for {
			remote.mu.Lock()
			published := remote.published[71]
			remote.mu.Unlock()
			if !published {
				return
			}
			select {
			case <-ctx.Done():
				t.Fatal("archived video visible", ctx.Err())
			case <-time.After(5 * time.Millisecond):
			}
		}
	}
	waitMissing()
	waitStats(t, ctx, l, func(s indexrepair.Stats) bool { return s.Clean == 1 })
	if _, err := db.Collection("removed-videos").DeleteOne(ctx, bson.M{"videoId": 71}); err != nil {
		t.Fatal(err)
	}
	remote.mu.Lock()
	remote.published[71] = true
	remote.mu.Unlock()
	waitMissing() // only the clean tombstone remains to correct a delayed remote write
}

type controlledRestore func(context.Context, int64, func(context.Context) error) error

func (f controlledRestore) RestoreIndex(ctx context.Context, id int64, fn func(context.Context) error) error {
	return f(ctx, id, fn)
}

func TestStaleExternalCompletionRechecksNewGeneration(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 8*time.Second)
	a := mongoadapters.ForDatabase(db)
	l := indexrepair.New(a, indexrepair.Settings{Hold: time.Millisecond, Lease: time.Second})
	if err := l.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	if err := l.Enroll(ctx, 11); err != nil {
		t.Fatal(err)
	}
	c, ok, err := l.Claim(ctx)
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	var next int64
	r := controlledRestore(func(call context.Context, id int64, fence func(context.Context) error) error {
		if err := a.Within(call, fence); err != nil {
			return err
		}
		// Simulate an old completion arriving after a newer synchronous writer
		// already reconciled and acknowledged the same identity.
		var err error
		next, err = l.Intent(ctx, id)
		if err != nil {
			return err
		}
		ok, err := l.Confirm(ctx, id, next)
		if err != nil || !ok {
			t.Fatal(ok, err)
		}
		return nil
	})
	if err := indexworker.Attempt(ctx, c, 500*time.Millisecond, l, r); err != nil {
		t.Fatal(err)
	}
	if err := db.Collection(indexrepair.WorkCollection).FindOne(ctx, bson.M{"_id": 11, "state": "waiting", "generation": next + 1}).Err(); err != nil {
		t.Fatal(err)
	}
	r = controlledRestore(func(ctx context.Context, _ int64, fence func(context.Context) error) error {
		err := a.Within(ctx, fence)
		if !errors.Is(err, indexworker.ErrLost) {
			t.Fatal(err)
		}
		return err
	})
	if err := indexworker.Attempt(ctx, c, 500*time.Millisecond, l, r); err != nil {
		t.Fatal(err)
	}
	if err := db.Collection(indexrepair.WorkCollection).FindOne(ctx, bson.M{"_id": 11, "generation": next + 1}).Err(); err != nil {
		t.Fatal(err)
	}
}

func TestQuiesceCancelsInFlightAndLeavesClaimForTakeover(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 10*time.Second)
	a := mongoadapters.ForDatabase(db)
	l := indexrepair.New(a, indexrepair.Settings{Lease: 150 * time.Millisecond})
	if err := l.Enroll(ctx, 17); err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	r := controlledRestore(func(call context.Context, _ int64, _ func(context.Context) error) error {
		close(entered)
		<-call.Done()
		<-release
		return call.Err()
	})
	u, err := indexworker.Unit(indexworker.Settings{Poll: time.Millisecond, AttemptTimeout: 100 * time.Millisecond, InventoryInterval: time.Hour}, l, r, indexrepair.Inventory{DB: a, Work: l}, nil)
	if err != nil {
		t.Fatal(err)
	}
	app, err := host.New(host.Plan{Units: []host.Unit{u}}, host.Options{ShutdownTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	deadline, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
	err = u.Quiesce(deadline)
	cancel()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	close(release)
	if err := app.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.Collection(indexrepair.WorkCollection).FindOne(ctx, bson.M{"_id": 17, "state": "running", "attempts": 1}).Err(); err != nil {
		t.Fatal(err)
	}
	for {
		c, ok, err := l.Claim(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			if c.ID != 17 || c.Attempts != 2 {
				t.Fatal(c)
			}
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(5 * time.Millisecond):
		}
	}
}

type fixtureTruth struct{ mongoadapters.Database }

func (s fixtureTruth) ReadAuthoritative(ctx context.Context, id int64) (api.IndexSource, bool, error) {
	var row struct {
		Pending *bool `bson:"pendingReview"`
	}
	e := s.DB.Collection("videos").FindOne(ctx, bson.M{"videoId": id}).Decode(&row)
	if errors.Is(e, mongo.ErrNoDocuments) {
		return api.IndexSource{}, false, nil
	}
	return api.IndexSource{}, row.Pending != nil && !*row.Pending, e
}

type fixtureBoundary struct{ mongoadapters.Database }

func (f fixtureBoundary) OwnCommit(ctx context.Context, fn func(context.Context) error) error {
	return f.Within(ctx, fn)
}
func (f fixtureBoundary) View(ctx context.Context) (transaction.View, error) {
	if ss := mongo.SessionFromContext(ctx); ss != nil && ss.TransactionRunning() {
		return transaction.Active, nil
	}
	return transaction.Public, nil
}
func (f fixtureBoundary) RequireJoined(ctx context.Context) error {
	v, _ := f.View(ctx)
	if v != transaction.Active {
		return transaction.ErrNotJoined
	}
	return nil
}

type report struct {
	Manual *struct {
		Items     []indexrepair.ManualItem
		NextAfter int64
	}
	Status   *struct{ Inventory indexrepair.Progress }
	Replayed *bool
}
