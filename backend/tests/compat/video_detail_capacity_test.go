package compat_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"runtime"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testsupport"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// BenchmarkVideoDetailCapacity runs a closed-loop load against the full HTTPS
// release. Each worker has one prewarmed client and issues one request at a time.
func BenchmarkVideoDetailCapacity(b *testing.B) {
	benchmarkVideoCapacity(b, nil)
}

func BenchmarkVersionedVideoDetailCapacity(b *testing.B) {
	for _, mode := range []string{"direct", "flight", "l1"} {
		b.Run(mode, func(b *testing.B) {
			benchmarkVideoCapacity(b, map[string]string{"VIDEO_DETAIL_MODE": mode, "VIDEO_DETAIL_WRITER_EPOCH": "capacity"})
		})
	}
}

func benchmarkVideoCapacity(b *testing.B, settings map[string]string) {
	ctx, db := mongotest.MongoDatabase(b, 0)
	addr := ""
	if settings != nil {
		settings = maps.Clone(settings)
		addr = detailMetricsAddr(b)
		settings["TELEMETRY_METRICS_LISTEN"] = addr
	}
	if mode := os.Getenv("DOKIDOKI_BENCH_WATCH_MODE"); mode != "" {
		if settings == nil {
			settings = make(map[string]string)
		}
		settings["HISTORY_WATCH_MODE"] = mode
	}
	site := fixtures.StartWithConfig(b, "dev", db, settings)
	id, err := bson.ObjectIDFromHex("123456789012345678901234")
	if err != nil {
		b.Fatal(err)
	}
	for collection, row := range map[string]bson.M{
		"user-auths": {"UUID": "reader", "uid": int64(7), "token": "active"},
		"user-infos": {"_publicDetailRevision": int64(1), "UUID": "owner", "uid": int64(8), "username": "Owner"},
		"videos":     {"_id": id, "_publicDetailRevision": int64(1), "videoId": int64(41), "title": "Light", "pendingReview": false, "uploaderUUID": "owner", "watchedCount": int64(9)},
	} {
		if _, err := db.Collection(collection).InsertOne(ctx, row); err != nil {
			b.Fatal(err)
		}
	}
	const prefix = `{"success":true,"message":"视频页 - 获取视频成功","video":{"_id":"123456789012345678901234","title":"Light","uploaderInfo":{"isFollowing":false,"isSelf":false,"uid":8,"username":"Owner"},"uploaderUUID":"owner",`
	const suffix = `},"isBlocked":false,"isBlockedByOther":false,"isHidden":false}` + "\n"
	for _, mode := range []struct {
		name, cookies, fields string
	}{
		{"anonymous", "", `"videoId":41,"watchedCount":9`},
		{"member", "uuid=reader; token=active", `"userHasDownvoted":false,"userHasUpvoted":false,"videoDownvoteCount":0,"videoId":41,"videoUpvoteCount":0,"watchedCount":9`},
	} {
		for _, width := range []int{1, 32, 128} {
			b.Run(fmt.Sprintf("%s/clients-%d", mode.name, width), func(b *testing.B) {
				// Each run starts with no personal visit, while the same product
				// pool and read dataset remain available to all workloads.
				for _, collection := range []string{"video-watch-records", "browsing-histories"} {
					if _, err := db.Collection(collection).DeleteMany(ctx, bson.M{"UUID": "reader", "uid": int64(7)}); err != nil {
						b.Fatal(err)
					}
				}
				workers := min(width, b.N)
				want := []byte(prefix + mode.fields + suffix)
				elapsed := make([]time.Duration, b.N)
				passed := make([]bool, b.N)
				const path = "/video?videoId=41"
				start := make(chan struct{})
				clients := make([]*http.Client, workers)
				for worker := range workers {
					// One transport per simulated browser keeps its TLS connection
					// available between warm-up and start, independent of the idle cap.
					transport := site.Client().Transport.(*http.Transport).Clone()
					client := &http.Client{Transport: transport, Timeout: site.Client().Timeout}
					b.Cleanup(client.CloseIdleConnections)
					status, _, err := testsupport.Request(ctx, client, site.URL, http.MethodGet, "/readyz", "", "")
					if err != nil || status != http.StatusOK {
						b.Fatalf("HTTPS warm-up status=%d err=%v", status, err)
					}
					clients[worker] = client
				}
				var ready, done sync.WaitGroup
				ready.Add(workers)
				for worker, client := range clients {
					done.Go(func() {
						ready.Done()
						<-start
						for i := worker; i < b.N; i += workers {
							begin := time.Now()
							status, headers, body, err := testsupport.RequestWithHeaders(ctx, client, site.URL, http.MethodGet, path, "", mode.cookies)
							elapsed[i] = time.Since(begin)
							passed[i] = err == nil && status == http.StatusOK && headers.Get("Content-Type") == contentJSONType && headers.Get("Cache-Control") == "no-store" && bytes.Equal(body, want)
						}
					})
				}
				ready.Wait()
				before := detailCounters(b, site, addr)
				resources := []metrics.Sample{{Name: "/cpu/classes/gc/total:cpu-seconds"}, {Name: "/gc/heap/live:bytes"}, {Name: "/memory/classes/heap/objects:bytes"}}
				metrics.Read(resources)
				gcStart := resources[0].Value.Float64()
				windowStart := time.Now()
				b.ReportAllocs()
				b.ResetTimer()
				close(start)
				done.Wait()
				b.StopTimer()
				windowEnd := time.Now()
				metrics.Read(resources)
				b.ReportMetric((resources[0].Value.Float64()-gcStart)*1000, "gc-cpu-ms")
				b.ReportMetric(float64(resources[1].Value.Uint64()), "live-heap-bytes")
				b.ReportMetric(float64(resources[2].Value.Uint64()), "heap-object-bytes")
				b.ReportMetric(float64(runtime.NumGoroutine()), "end-goroutines")
				ok := 0
				for _, correct := range passed {
					if correct {
						ok++
					}
				}
				capacityDistribution(b, elapsed, "")
				b.ReportMetric(float64(b.N-ok), "failed")
				capacityResults(b, ok)
				verifyVideoCapacityVisits(b, ctx, db, mode.cookies != "", windowStart, windowEnd)
				if addr != "" {
					after := detailCounters(b, site, addr)
					for _, key := range []string{"db-read", "db-write", "hit", "load", "join", "bypass"} {
						b.ReportMetric(float64(after[key]-before[key]), key)
					}
				}
			})
		}
	}
}

func verifyVideoCapacityVisits(b *testing.B, ctx context.Context, db *mongo.Database, member bool, begin, end time.Time) {
	b.Helper()
	histories := db.Collection("browsing-histories")
	watches := db.Collection("video-watch-records")
	expectHistory := int64(0)
	minWatches, maxWatches := int64(0), int64(0)
	if member {
		expectHistory, minWatches, maxWatches = 1, 1, 1
		if begin.Year() != end.Year() || begin.YearDay() != end.YearDay() {
			maxWatches = 2
		}
		var row struct {
			Updated int64   `bson:"lastUpdateDateTime"`
			Edited  int64   `bson:"editDateTime"`
			Anchor  *string `bson:"anchor"`
		}
		err := histories.FindOne(ctx, bson.M{"UUID": "reader", "uid": int64(7), "category": "video", "id": "41"}).Decode(&row)
		if err != nil || row.Anchor != nil || row.Updated != row.Edited || row.Updated < begin.UnixMilli() || row.Updated > end.UnixMilli() {
			b.Fatalf("unexpected history after timed requests: %+v, %v", row, err)
		}
	}
	total, err := histories.CountDocuments(ctx, bson.M{})
	if err != nil || total != expectHistory {
		b.Fatalf("history count %d, want %d: %v", total, expectHistory, err)
	}
	watchCount, err := watches.CountDocuments(ctx, bson.M{})
	if err != nil || watchCount < minWatches || watchCount > maxWatches {
		b.Fatalf("watch count %d, want %d..%d: %v", watchCount, minWatches, maxWatches, err)
	}
	valid, err := watches.CountDocuments(ctx, bson.M{"UUID": "reader", "uid": int64(7), "videoId": int64(41), "createBy": "reader", "editBy": "reader", "watchDateTime": bson.M{"$gte": begin.UnixMilli(), "$lte": end.UnixMilli()}})
	if err != nil || valid != watchCount {
		b.Fatalf("watch timestamps or subject changed: %d/%d, %v", valid, watchCount, err)
	}
	valid, err = db.Collection("videos").CountDocuments(ctx, bson.M{"videoId": int64(41), "watchedCount": int64(9)})
	if err != nil || valid != 1 {
		b.Fatalf("video counter changed: %d, %v", valid, err)
	}
	b.ReportMetric(float64(total), "history-rows")
	b.ReportMetric(float64(watchCount), "watch-rows")
}

func detailMetricsAddr(t testing.TB) string {
	t.Helper()
	socket, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := socket.Addr().String()
	if err := socket.Close(); err != nil {
		t.Fatal(err)
	}
	return addr
}

func detailCounters(t testing.TB, site *fixtures.Server, addr string) map[string]int {
	t.Helper()
	out := map[string]int{}
	if addr == "" {
		return out
	}
	req, err := http.NewRequestWithContext(t.Context(), "GET", "http://"+addr+"/metrics", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := site.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != 200 {
		t.Fatal("metrics unavailable", err)
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if !strings.HasPrefix(line, "dokidoki_observations_total{") {
			continue
		}
		labels, num, ok := strings.Cut(line, "} ")
		if !ok {
			continue
		}
		_, labels, _ = strings.Cut(labels, "{")
		fields := map[string]string{}
		for entry := range strings.SplitSeq(labels, ",") {
			k, v, _ := strings.Cut(entry, "=")
			fields[k] = strings.Trim(v, "\\\"")
		}
		n, err := strconv.Atoi(num)
		if err != nil {
			t.Fatal(err)
		}
		switch fields["signal"] {
		case "video.detail":
			out[fields["outcome"]] += n
		case "mongo.command":
			switch fields["operation"] {
			case "read", "transaction.read":
				out["db-read"] += n
			case "write", "transaction.write":
				out["db-write"] += n
			}
		}
	}
	return out
}
