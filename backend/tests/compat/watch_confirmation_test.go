package compat_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testsupport"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func seedWatchRoute(t *testing.T, ctx context.Context, db *mongo.Database) {
	t.Helper()
	for collection, doc := range map[string]bson.M{
		"user-auths": {"UUID": "reader", "uid": int64(7), "token": "active"},
		"user-infos": {"UUID": "owner", "uid": int64(8), "username": "Owner"},
		"videos":     {"videoId": int64(41), "title": "Watch", "pendingReview": false, "uploaderUUID": "owner", "watchedCount": int64(9)},
	} {
		if _, err := db.Collection(collection).InsertOne(ctx, doc); err != nil {
			t.Fatal(err)
		}
	}
}
func TestConfirmedWatchHTTPRejectsRotatedCredentials(t *testing.T) {
	for _, mode := range []string{"sync", "coalesce"} {
		t.Run(mode, func(t *testing.T) {
			ctx, db := mongotest.MongoDatabase(t, 0)
			seedWatchRoute(t, ctx, db)
			site := fixtures.StartWithConfig(t, "dev", db, map[string]string{"HISTORY_WATCH_MODE": mode})
			read := func(token string) {
				t.Helper()
				status, _, _, err := testsupport.RequestWithHeaders(ctx, site.Client(), site.URL, http.MethodGet, "/video?videoId=41", "", "uuid=reader; token="+token)
				if err != nil || status != http.StatusOK {
					t.Fatal(status, err)
				}
			}
			read("active")
			watch := db.Collection("video-watch-records")
			filter := bson.M{"UUID": "reader", "uid": 7, "videoId": 41}
			if n, err := watch.CountDocuments(ctx, filter); n != 1 || err != nil {
				t.Fatal("returned before watch visible", n, err)
			}
			histories := db.Collection("browsing-histories")
			progress := bson.M{"UUID": "reader", "uid": 7, "category": "video", "id": "41"}
			if _, err := histories.UpdateOne(ctx, progress, bson.M{"$set": bson.M{"anchor": "4", "lastUpdateDateTime": int64(3)}}); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Collection("user-auths").UpdateOne(ctx, bson.M{"UUID": "reader"}, bson.M{"$set": bson.M{"token": "rotated"}}); err != nil {
				t.Fatal(err)
			}
			if _, err := watch.DeleteOne(ctx, filter); err != nil {
				t.Fatal(err)
			}
			read("active")
			if n, err := watch.CountDocuments(ctx, filter); n != 0 || err != nil {
				t.Fatal("stale credential wrote watch", n, err)
			}
			var row struct {
				Anchor  string `bson:"anchor"`
				Updated int64  `bson:"lastUpdateDateTime"`
			}
			if err := histories.FindOne(ctx, progress).Decode(&row); err != nil || row.Anchor != "4" || row.Updated != 3 {
				t.Fatal("stale credential touched other progress", row, err)
			}
			read("rotated")
			if n, err := watch.CountDocuments(ctx, filter); n != 1 || err != nil {
				t.Fatal("valid rotated credential did not persist", n, err)
			}
			if err := histories.FindOne(ctx, progress).Decode(&row); err != nil || row.Anchor != "4" || row.Updated <= 3 {
				t.Fatal("separate history touch lost explicit progress", row, err)
			}
		})
	}
}

// All three normal release configurations address the same disposable database.
// An explicit progress rollback interleaved with each watch must remain visible.
func TestWatchReleaseSwitchPreservesDailyFactAndHistory(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	seedWatchRoute(t, ctx, db)
	now := time.Now()
	tomorrow := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location()).UnixMilli()
	watch := db.Collection("video-watch-records")
	fixed := bson.NewObjectID()
	if _, err := watch.InsertOne(ctx, bson.D{{Key: "_id", Value: fixed}, {Key: "UUID", Value: "reader"}, {Key: "uid", Value: int64(7)}, {Key: "videoId", Value: int64(41)}, {Key: "watchDateTime", Value: tomorrow}, {Key: "historicExtra", Value: "old"}}); err != nil {
		t.Fatal(err)
	}
	readWatch := func() bson.Raw {
		t.Helper()
		row, err := watch.FindOne(ctx, bson.M{"_id": fixed}).Raw()
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	initial := readWatch()
	for i, mode := range []string{"sync", "coalesce", "sync"} {
		t.Run(fmt.Sprintf("%d-%s", i, mode), func(t *testing.T) {
			site, stop := fixtures.Open(t, "dev", db, map[string]string{"HISTORY_WATCH_MODE": mode})
			defer stop()
			cookies := "uuid=reader; uid=7; token=active"
			anchor := []string{"18", "4", "2"}[i]
			body := fmt.Sprintf(`{"uuid":"reader","category":"video","id":"41","anchor":%q}`, anchor)
			status, _, response, err := testsupport.RequestWithHeaders(ctx, site.Client(), site.URL, http.MethodPost, "/history/merge", body, cookies)
			var reply struct {
				Success bool
				Result  struct{ Anchor string }
			}
			if err != nil || status != http.StatusOK || json.Unmarshal(response, &reply) != nil || !reply.Success || reply.Result.Anchor != anchor {
				t.Fatalf("explicit progress %d %s %v", status, response, err)
			}
			status, _, response, err = testsupport.RequestWithHeaders(ctx, site.Client(), site.URL, http.MethodGet, "/video?videoId=41", "", cookies)
			var detail struct{ Success bool }
			if err != nil || status != http.StatusOK || json.Unmarshal(response, &detail) != nil || !detail.Success {
				t.Fatalf("watch %d %s %v", status, response, err)
			}
			if !bytes.Equal(initial, readWatch()) {
				t.Fatal("release changed historical native row")
			}
			if n, err := watch.CountDocuments(ctx, bson.M{}); err != nil || n != 1 {
				t.Fatal("watch count", n, err)
			}
			var progress struct{ Anchor string }
			if err := db.Collection("browsing-histories").FindOne(ctx, bson.M{"UUID": "reader", "uid": 7, "id": "41", "category": "video"}).Decode(&progress); err != nil || progress.Anchor != anchor {
				t.Fatal("watch changed independently committed progress", progress, err)
			}
		})
	}
}

func watchTop(t *testing.T, ctx context.Context, db *mongo.Database) map[string]map[string]int64 {
	t.Helper()
	var top struct{ Totals bson.Raw }
	if err := db.Client().Database("admin").RunCommand(ctx, bson.D{{Key: "top", Value: 1}}).Decode(&top); err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]int64{}
	for _, name := range []string{"video-watch-records", "browsing-histories"} {
		out[name] = map[string]int64{}
		row, ok := top.Totals.Lookup(db.Name() + "." + name).DocumentOK()
		if !ok {
			t.Fatalf("missing collection statistics %s", name)
		}
		entries, err := row.Elements()
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			doc, ok := e.Value().DocumentOK()
			if !ok {
				continue
			}
			if n, ok := doc.Lookup("count").AsInt64OK(); ok {
				out[name][e.Key()] = n
			}
		}
	}
	return out
}

func runWatchBurst(t *testing.T, request func(int) error) {
	t.Helper()
	start := make(chan struct{})
	var ready, done sync.WaitGroup
	ready.Add(128)
	results := make(chan error, 128)
	for i := range 128 {
		done.Go(func() {
			ready.Done()
			<-start
			results <- request(i)
		})
	}
	ready.Wait()
	close(start)
	done.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}
}

// The normal path needs only the disposable test database. The opt-in profiler
// measures the same hot key without including the independent-reader checks.
func TestWatchCommandDistribution(t *testing.T) {
	for _, mode := range []string{"sync", "coalesce"} {
		t.Run(mode, func(t *testing.T) {
			ctx, db := mongotest.MongoDatabase(t, 0)
			seedWatchRoute(t, ctx, db)
			site := fixtures.StartWithConfig(t, "dev", db, map[string]string{"HISTORY_WATCH_MODE": mode})
			get := func(uuid, token string) error {
				status, _, body, err := testsupport.RequestWithHeaders(ctx, site.Client(), site.URL, http.MethodGet, "/video?videoId=41", "", "uuid="+uuid+"; token="+token)
				if err != nil {
					return err
				}
				var detail struct {
					Success bool
					Video   struct{ VideoID, WatchedCount int64 }
				}
				if status != http.StatusOK || json.Unmarshal(body, &detail) != nil || !detail.Success || detail.Video.VideoID != 41 || detail.Video.WatchedCount != 9 {
					return fmt.Errorf("unexpected video response for %s: %d %s", uuid, status, body)
				}
				return nil
			}
			begin := time.Now()
			if err := get("reader", "active"); err != nil {
				t.Fatal(err)
			}
			history := db.Collection("browsing-histories")
			hot := bson.M{"UUID": "reader", "uid": int64(7), "category": "video", "id": "41"}
			result, err := history.UpdateOne(ctx, hot, bson.M{"$set": bson.M{"anchor": "4", "lastUpdateDateTime": int64(1)}})
			if err != nil || result.MatchedCount != 1 {
				t.Fatal("missing initial confirmed history", result, err)
			}
			var report func()
			if os.Getenv("DOKIDOKI_BENCH_WATCH_PROFILE") == "1" {
				report = measureWatchCommands(t, ctx, db, mode)
			}
			runWatchBurst(t, func(int) error { return get("reader", "active") })
			if report != nil {
				report()
			}
			hot["anchor"] = "4"
			hot["lastUpdateDateTime"] = bson.M{"$gt": int64(1)}
			if err := history.FindOne(ctx, hot).Err(); err != nil {
				t.Fatal("overlapping views lost explicit progress or did not confirm history", err)
			}
			end := time.Now()
			maxDaily := int64(1)
			if begin.Year() != end.Year() || begin.YearDay() != end.YearDay() {
				maxDaily = 2
			}
			if n, err := db.Collection("video-watch-records").CountDocuments(ctx, bson.M{"UUID": "reader", "uid": int64(7), "videoId": int64(41)}); err != nil || n < 1 || n > maxDaily {
				t.Fatal("shared viewer daily records", n, err)
			}

			// Each reader starts with separate progress. Check its own durable watch
			// and refreshed history immediately after its authenticated HTTP response.
			var accounts, progress []any
			for i := range 128 {
				uuid := fmt.Sprintf("independent-%d", i)
				uid := int64(100 + i)
				email := uuid + "@example.test"
				accounts = append(accounts, bson.M{"UUID": uuid, "uid": uid, "email": email, "emailLowerCase": email, "token": uuid})
				progress = append(progress, bson.M{"UUID": uuid, "uid": uid, "category": "video", "id": "41", "anchor": uuid, "lastUpdateDateTime": int64(1)})
			}
			if _, err := db.Collection("user-auths").InsertMany(ctx, accounts); err != nil {
				t.Fatal(err)
			}
			if _, err := history.InsertMany(ctx, progress); err != nil {
				t.Fatal(err)
			}
			runWatchBurst(t, func(i int) error {
				uuid := fmt.Sprintf("independent-%d", i)
				uid := int64(100 + i)
				if err := get(uuid, uuid); err != nil {
					return err
				}
				if err := db.Collection("video-watch-records").FindOne(ctx, bson.M{"UUID": uuid, "uid": uid, "videoId": int64(41), "watchDateTime": bson.M{"$gt": 0}}).Err(); err != nil {
					return fmt.Errorf("unconfirmed daily watch for %s: %w", uuid, err)
				}
				if err := history.FindOne(ctx, bson.M{"UUID": uuid, "uid": uid, "category": "video", "id": "41", "anchor": uuid, "lastUpdateDateTime": bson.M{"$gt": int64(1)}}).Err(); err != nil {
					return fmt.Errorf("unconfirmed independent progress for %s: %w", uuid, err)
				}
				return nil
			})
			t.Log("128 shared views and 128 independent views confirmed their durable watch and history")
		})
	}
}

func measureWatchCommands(t *testing.T, ctx context.Context, db *mongo.Database, mode string) func() {
	t.Helper()
	if err := db.RunCommand(ctx, bson.D{{Key: "create", Value: "system.profile"}, {Key: "capped", Value: true}, {Key: "size", Value: int64(16 << 20)}}).Err(); err != nil {
		t.Fatal(err)
	}
	if err := db.RunCommand(ctx, bson.D{{Key: "profile", Value: 1}, {Key: "filter", Value: bson.M{"ns": bson.M{"$in": bson.A{db.Name() + ".video-watch-records", db.Name() + ".browsing-histories"}}}}}).Err(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stop, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = db.RunCommand(stop, bson.D{{Key: "profile", Value: 0}}).Err()
	})
	before := watchTop(t, ctx, db)

	return func() {
		if err := db.RunCommand(ctx, bson.D{{Key: "profile", Value: 0}}).Err(); err != nil {
			t.Fatal(err)
		}
		after := watchTop(t, ctx, db)
		for _, collection := range []string{"video-watch-records", "browsing-histories"} {
			for k, v := range before[collection] {
				after[collection][k] -= v
			}
			storage := after[collection]
			t.Logf("%s %s totals=%v", mode, collection, storage)
			switch {
			case collection == "browsing-histories" && storage["writeLock"] != 128:
				t.Fatalf("individual history writes=%d, want 128", storage["writeLock"])
			case collection == "video-watch-records" && mode == "sync" && storage["update"] != 128:
				t.Fatalf("individual watch writes=%d, want 128", storage["update"])
			case collection == "video-watch-records" && mode == "coalesce" && (storage["update"] < 1 || storage["update"] >= 128):
				t.Fatalf("expected overlapping watch writes to combine, got %d", storage["update"])
			}
			cur, err := db.Collection("system.profile").Find(ctx, bson.M{"ns": db.Name() + "." + collection})
			if err != nil {
				t.Fatal(err)
			}
			var rows []struct {
				Op      string
				Millis  int64
				Ts      time.Time
				Command bson.M
			}
			if err := cur.All(ctx, &rows); err != nil {
				t.Fatal(err)
			}
			if len(rows) == 0 {
				t.Fatal("missing measured commands", collection)
			}
			bins := map[int64]int{}
			var latency []int64
			counts := map[string]int{}
			for _, row := range rows {
				kind := row.Op
				if row.Command["aggregate"] != nil {
					kind = "aggregate"
				}
				if row.Command["findAndModify"] != nil {
					kind = "findAndModify"
				}
				counts[kind]++
				bins[row.Ts.UnixMilli()/5]++
				latency = append(latency, row.Millis)
			}
			if collection == "browsing-histories" && counts["findAndModify"] != 128 {
				t.Logf("profiler sampled %d of 128 individual progress writes", counts["findAndModify"])
			}
			if collection == "video-watch-records" && mode == "sync" && counts["update"] != 128 {
				t.Logf("profiler sampled %d of 128 individual watch writes", counts["update"])
			}
			maxBin := 0
			for _, value := range bins {
				maxBin = max(maxBin, value)
			}
			slices.Sort(latency)
			t.Logf("%s %s ops=%v n=%d max-completions-per-5ms=%d server-p95-ms=%d", mode, collection, counts, len(rows), maxBin, latency[(len(latency)-1)*95/100])
		}
	}
}
