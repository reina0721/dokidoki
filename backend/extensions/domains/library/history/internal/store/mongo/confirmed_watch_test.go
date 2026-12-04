package store

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/watch"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/event"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func watchHost(t testing.TB, s watch.Storage) (*watch.Buffer, *host.App) {
	t.Helper()
	b := watch.New(s, nil)
	a, err := host.New(host.Plan{Units: []host.Unit{b.Unit("confirmed-watch")}}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := a.Stop(stop); err != nil {
			t.Error(err)
		}
	})
	return b, a
}
func TestConcurrentHostsRollbackAndIndividualHistory(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	src := mongoadapters.ForDatabase(db)
	w := Writer{Database: src, Docs: src, Boundary: mongotest.SessionView{Database: src.Database()}}
	a, first := watchHost(t, w)
	b, second := watchHost(t, w)
	day := time.Date(2025, 7, 1, 12, 0, 0, 0, time.UTC)
	o := watch.Observation{UUID: "viewer", UID: 3, Video: 40, At: day}
	gate := make(chan struct{})
	errs := make(chan error, 64)
	for i := range 64 {
		go func() {
			<-gate
			writer := a
			if i%2 == 1 {
				writer = b
			}
			errs <- writer.Record(ctx, o)
		}()
	}
	close(gate)
	for range 64 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	records := db.Collection("video-watch-records")
	match, _ := watchDocuments(o)
	if n, err := records.CountDocuments(ctx, match); n != 1 || err != nil {
		t.Fatal("two hosts lost or duplicated watch", n, err)
	}
	// Token rotation and access checks remain with the caller. A different accepted
	// identity must never share the first identity's persisted acknowledgement.
	o.UID = 4
	o.UUID = "rotated"
	if err := b.Record(ctx, o); err != nil {
		t.Fatal(err)
	}
	if n, err := records.CountDocuments(ctx, bson.M{}); n != 2 || err != nil {
		t.Fatal("identity leaked", n, err)
	}
	small, large := "2", "90"
	if _, err := w.MergeBrowsingHistory(ctx, "viewer", 3, "video", "40", &large, 91); err != nil {
		t.Fatal(err)
	}
	if _, err := w.MergeBrowsingHistory(ctx, "viewer", 3, "video", "40", &small, 92); err != nil {
		t.Fatal(err)
	}
	if err := w.RecordHistory(ctx, "viewer", 3, 40, day); err != nil {
		t.Fatal(err)
	}
	if n, err := db.Collection("browsing-histories").CountDocuments(ctx, bson.M{"anchor": "2", "lastUpdateDateTime": day.UnixMilli()}); n != 1 || err != nil {
		t.Fatal("progress overwritten", n, err)
	}
	if err := first.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if err := second.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if err := w.RecordWatch(ctx, "viewer", 3, 40, day.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n, err := records.CountDocuments(ctx, match); n != 1 || err != nil {
		t.Fatal("original writer cannot take over", n, err)
	}
	abort := errors.New("abort transaction")
	err := src.Within(ctx, func(tx context.Context) error {
		o.UUID = "tx"
		if !w.Independent(tx) {
			return errors.New("transaction eligible for detached write")
		}
		if err := w.Write(tx, o); err != nil {
			return err
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	if n, err := records.CountDocuments(ctx, bson.M{"UUID": "tx"}); n != 0 || err != nil {
		t.Fatal("aborted record survived", n, err)
	}
}
func TestConfirmUnknownWatchUsesTheNaturalRange(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	coll := db.Collection("video-watch-records")
	o := watch.Observation{UUID: "viewer", UID: 7, Video: 43, At: time.Unix(1781481600, 0).UTC().Add(time.Hour)}
	match, update := watchDocuments(o)
	unknown := mongo.CommandError{Code: 91, Labels: []string{"RetryableWriteError"}}
	if ok, err := confirmWatch(ctx, coll, match, update, nil, unknown, true); ok || err == nil {
		t.Fatal("unknown absent was acknowledged", ok, err)
	}
	for i := range 2 {
		if _, err := coll.InsertOne(ctx, bson.M{"UUID": o.UUID, "uid": o.UID, "videoId": o.Video, "watchDateTime": o.At.UnixMilli(), "legacy": i}); err != nil {
			t.Fatal(err)
		}
		ok, err := confirmWatch(ctx, coll, match, update, nil, unknown, true)
		if err != nil || ok != (i == 0) {
			t.Fatal("unknown legacy identity", i, ok, err)
		}
	}
	// With two matching legacy rows the leader must obtain an actual independent
	// acknowledgement. A marked update shows precisely one retry reached storage.
	mark := bson.M{"$set": bson.M{"individual-confirmation": true}}
	if ok, err := confirmWatch(ctx, coll, match, mark, nil, unknown, true); ok || err != nil {
		t.Fatal(ok, err)
	}
	if n, err := coll.CountDocuments(ctx, bson.M{"individual-confirmation": true}); err != nil || n != 1 {
		t.Fatal("ambiguous leader skipped its own write", n, err)
	}
	denied := &mongo.CommandError{Code: 13, Message: "denied"}
	if ok, err := confirmWatch(ctx, coll, match, update, nil, denied, true); ok || !errors.Is(err, denied) {
		t.Fatal("ordinary failure inferred success", ok, err)
	}
}

// A native unordered batch may commit after an earlier indexed failure. Its
// collection-level matched count cannot identify a successful historical match.
func TestWatchUnorderedBulkRequiresPerItemConfirmation(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	coll := db.Collection("video-watch-records")
	o := watch.Observation{UUID: "bulk", UID: 7, At: time.Unix(1781485200, 0).UTC()}
	var models []mongo.WriteModel
	filters := make([]bson.M, 4)
	for i := range 4 {
		o.Video = int64(i + 1)
		match, update := watchDocuments(o)
		filters[i] = match
		if i == 0 || i == 1 {
			if _, err := coll.InsertOne(ctx, bson.M{"UUID": o.UUID, "uid": o.UID, "videoId": o.Video, "watchDateTime": o.At.UnixMilli()}); err != nil {
				t.Fatal(err)
			}
		}
		if i == 1 {
			update = bson.M{"$set": bson.M{"_id": "immutable"}}
		}
		models = append(models, mongo.NewUpdateOneModel().SetFilter(match).SetUpdate(update).SetUpsert(true))
	}
	result, err := coll.BulkWrite(ctx, models, options.BulkWrite().SetOrdered(false))
	var partial mongo.BulkWriteException
	if !errors.As(err, &partial) || len(partial.WriteErrors) != 1 || partial.WriteErrors[0].Index != 1 || partial.WriteErrors[0].Code != 66 {
		t.Fatalf("failed item classification: %v", err)
	}
	if result == nil || result.MatchedCount != 1 || result.UpsertedCount != 2 || result.UpsertedIDs[2] == nil || result.UpsertedIDs[3] == nil {
		t.Fatalf("partial result: %+v", result)
	}
	for i, filter := range filters {
		if n, err := coll.CountDocuments(ctx, filter); err != nil || n != 1 {
			t.Fatalf("item %d rows=%d err=%v", i, n, err)
		}
	}
	// The failed item's pre-existing row still matches its natural key. A reread
	// alone cannot turn the permanent write error into an acknowledgement.
	t.Logf("known failure index=%d code=%d; matched=%d, upserted indices=2,3; old failed key still exists", partial.WriteErrors[0].Index, partial.WriteErrors[0].Code, result.MatchedCount)
}

type parkedWatch struct {
	Writer
	phase string
}

func (p parkedWatch) Shared(ctx context.Context, o watch.Observation, seal func() bool) (bool, error) {
	if p.phase == "before" {
		fmt.Println("WATCH_BEFORE_WRITE")
		<-ctx.Done()
		return false, ctx.Err()
	}
	ok, err := p.Writer.Shared(ctx, o, seal)
	if err == nil && p.phase == "uncertain" {
		fmt.Println("WATCH_WRITTEN_UNCONFIRMED")
		<-ctx.Done()
		return false, ctx.Err()
	}
	return ok, err
}

func runWatchProcessChild(t *testing.T, name string) {
	t.Helper()
	id, err := bson.ObjectIDFromHex(strings.TrimPrefix(name, "dokidoki_test_"))
	if err != nil || "dokidoki_test_"+id.Hex() != name {
		t.Fatal("child requires parent test database")
	}
	client, err := mongo.Connect(options.Client().ApplyURI(os.Getenv("DOKIDOKI_TEST_MONGODB_URI")))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Disconnect(t.Context())
	src := mongoadapters.ForDatabase(client.Database(name))
	phase := os.Getenv("DOKIDOKI_WATCH_CHILD_PHASE")
	b, _ := watchHost(t, parkedWatch{Writer: Writer{Database: src, Docs: src, Boundary: mongotest.SessionView{Database: src.Database()}}, phase: phase})
	o := watch.Observation{UUID: phase, UID: 7, Video: 43, At: time.Unix(1781485200, 0).UTC()}
	if err := b.Record(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	fmt.Println("WATCH_ACKNOWLEDGED")
	<-t.Context().Done()
}

func TestWatchCrashBeforeAndAfterConfirmation(t *testing.T) {
	if name := os.Getenv("DOKIDOKI_WATCH_CHILD_DB"); name != "" {
		runWatchProcessChild(t, name)
		return
	}
	ctx, db := mongotest.MongoDatabase(t, 0)
	src := mongoadapters.ForDatabase(db)
	w := Writer{Database: src, Docs: src, Boundary: mongotest.SessionView{Database: src.Database()}}
	for _, tc := range []struct {
		phase, marker string
		count         int64
	}{{"before", "WATCH_BEFORE_WRITE", 0}, {"uncertain", "WATCH_WRITTEN_UNCONFIRMED", 1}, {"after", "WATCH_ACKNOWLEDGED", 1}} {
		t.Run(tc.phase, func(t *testing.T) {
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			deadline, done := context.WithTimeout(t.Context(), 20*time.Second)
			defer done()
			cmd := exec.CommandContext(deadline, exe, "-test.run=^TestWatchCrashBeforeAndAfterConfirmation$", "-test.v")
			cmd.Env = append(os.Environ(), "DOKIDOKI_WATCH_CHILD_PHASE="+tc.phase, "DOKIDOKI_WATCH_CHILD_DB="+db.Name())
			pipe, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			cmd.Stderr = cmd.Stdout
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			scan := bufio.NewScanner(pipe)
			found := false
			var out strings.Builder
			for scan.Scan() {
				out.WriteString(scan.Text())
				out.WriteByte('\n')
				if scan.Text() == tc.marker {
					found = true
					break
				}
			}
			if found {
				if err := cmd.Process.Kill(); err != nil {
					t.Fatal(err)
				}
			}
			err = cmd.Wait()
			if !found || err == nil {
				t.Fatalf("process not killed at %s: %s, %v", tc.marker, out.String(), err)
			}
			o := watch.Observation{UUID: tc.phase, UID: 7, Video: 43, At: time.Unix(1781485200, 0).UTC()}
			match, _ := watchDocuments(o)
			coll := db.Collection("video-watch-records")
			if n, err := coll.CountDocuments(ctx, match); err != nil || n != tc.count {
				t.Fatal("incorrect state after forced exit", n, err)
			}
			if err := w.Write(ctx, o); err != nil {
				t.Fatal(err)
			}
			b, _ := watchHost(t, w)
			if err := b.Record(ctx, o); err != nil {
				t.Fatal(err)
			}
			if n, err := coll.CountDocuments(ctx, match); err != nil || n != 1 {
				t.Fatal("resume duplicated or lost the fact", n, err)
			}
		})
	}
}
func BenchmarkConfirmedDailyWatch(b *testing.B) {
	var writes, reads atomic.Int64
	monitor := &event.CommandMonitor{Started: func(_ context.Context, e *event.CommandStartedEvent) {
		if e.CommandName == "update" {
			writes.Add(1)
		} else if e.CommandName == "aggregate" {
			reads.Add(1)
		}
	}}
	ctx, db := mongotest.MongoDatabaseWithMonitor(b, 0, monitor)
	src := mongoadapters.ForDatabase(db)
	w := Writer{Database: src, Docs: src, Boundary: mongotest.SessionView{Database: src.Database()}}
	for _, mode := range []string{"sync", "coalesce"} {
		for _, width := range []int{1, 32, 128} {
			for _, keys := range []int{1, 32} {
				b.Run(fmt.Sprintf("%s/workers-%d/keys-%d", mode, width, keys), func(b *testing.B) {
					buffered, _ := watchHost(b, w)
					run := w.Write
					if mode == "coalesce" {
						run = buffered.Record
					}
					rows := db.Collection("video-watch-records")
					if _, err := rows.DeleteMany(ctx, bson.M{}); err != nil {
						b.Fatal(err)
					}
					// Measure the steady-state overlapping read path. The separate two-host
					// test exercises simultaneous insertion into an initially empty collection.
					for video := range min(keys, b.N) {
						if err := w.Write(ctx, watch.Observation{UUID: "capacity", UID: 7, Video: int64(video), At: time.Unix(1781485200, 0).UTC()}); err != nil {
							b.Fatal(err)
						}
					}
					var sequence atomic.Int64
					durations := make([]time.Duration, b.N)
					errs := make([]error, b.N)
					var wg, ready sync.WaitGroup
					start := make(chan struct{})
					workers := min(width, b.N)
					ready.Add(workers)
					for range workers {
						wg.Go(func() {
							ready.Done()
							<-start
							for {
								idx := int(sequence.Add(1) - 1)
								if idx >= b.N {
									return
								}
								o := watch.Observation{UUID: "capacity", UID: 7, Video: int64(idx % keys), At: time.Unix(1781485200, 0).UTC()}
								begin := time.Now()
								errs[idx] = run(ctx, o)
								durations[idx] = time.Since(begin)
							}
						})
					}
					ready.Wait()
					writes.Store(0)
					reads.Store(0)
					b.ReportAllocs()
					b.ResetTimer()
					close(start)
					wg.Wait()
					b.StopTimer()
					for _, err := range errs {
						if err != nil {
							b.Fatal(err)
						}
					}
					b.ReportMetric(float64(writes.Load())/float64(b.N), "writes/ack")
					b.ReportMetric(float64(reads.Load())/float64(b.N), "checks/ack")
					slices.Sort(durations)
					for _, p := range []int{50, 95, 99} {
						b.ReportMetric(float64(durations[(len(durations)-1)*p/100].Microseconds()), "p"+strconv.Itoa(p)+"-us")
					}
					if n, err := rows.CountDocuments(ctx, bson.M{}); err != nil || n != int64(min(keys, b.N)) {
						b.Fatal("missing acknowledged facts", n, err)
					}
				})
			}
		}
	}
}
