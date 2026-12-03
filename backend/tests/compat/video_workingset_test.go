package compat_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testsupport"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"
)

func coldID(id int64) bson.ObjectID {
	var raw bson.ObjectID
	binary.BigEndian.PutUint64(raw[4:], uint64(id))
	return raw
}

func BenchmarkVideoDetailWorkingSet(b *testing.B) {
	for _, size := range []int{1000, 10000} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			ctx, db := mongotest.MongoDatabase(b, 0)
			_, err := db.Collection("user-infos").InsertOne(ctx, bson.M{"_publicDetailRevision": int64(1), "UUID": "author", "username": "A"})
			if err != nil {
				b.Fatal(err)
			}
			rows := make([]any, 0, size)
			for i := 1; i <= size; i++ {
				id := int64(i)
				rows = append(rows, bson.M{"_id": coldID(id), "_publicDetailRevision": int64(1), "videoId": id, "title": "sample", "uploaderUUID": "author", "pendingReview": false})
			}
			if _, err := db.Collection("videos").InsertMany(ctx, rows); err != nil {
				b.Fatal(err)
			}
			for _, mode := range []string{"direct", "l1"} {
				for _, width := range []int{1, 32, 128} {
					b.Run(fmt.Sprintf("%s/clients-%d", mode, width), func(b *testing.B) {
						addr := detailMetricsAddr(b)
						site := fixtures.StartWithConfig(b, "dev", db, map[string]string{"VIDEO_DETAIL_MODE": mode, "VIDEO_DETAIL_WRITER_EPOCH": "working-set", "TELEMETRY_METRICS_LISTEN": addr})
						workers := min(width, b.N)
						clients := make([]*http.Client, workers)
						for i := range workers {
							c := &http.Client{Transport: site.Client().Transport.(*http.Transport).Clone(), Timeout: site.Client().Timeout}
							b.Cleanup(c.CloseIdleConnections)
							clients[i] = c
							if status, _, err := testsupport.Request(ctx, c, site.URL, "GET", "/readyz", "", ""); status != 200 || err != nil {
								b.Fatal(status, err)
							}
						}
						paths := make([]string, b.N)
						expected := make([][]byte, b.N)
						for i := range b.N {
							id := int64((i*7919+11)%size + 1)
							paths[i] = "/video?videoId=" + strconv.FormatInt(id, 10)
							expected[i] = []byte(fmt.Sprintf(`{"success":true,"message":"视频页 - 获取视频成功","video":{"_id":"%s","title":"sample","uploaderInfo":{"isFollowing":false,"isSelf":false,"username":"A"},"uploaderUUID":"author","videoId":%d},"isBlocked":false,"isBlockedByOther":false,"isHidden":false}`, coldID(id).Hex(), id) + "\n")
						}
						start := make(chan struct{})
						elapsed := make([]time.Duration, b.N)
						passed := make([]bool, b.N)
						var done, ready sync.WaitGroup
						ready.Add(workers)
						for worker, c := range clients {
							done.Go(func() {
								ready.Done()
								<-start
								for i := worker; i < b.N; i += workers {
									begin := time.Now()
									status, h, raw, e := testsupport.RequestWithHeaders(ctx, c, site.URL, "GET", paths[i], "", "")
									elapsed[i] = time.Since(begin)
									passed[i] = e == nil && status == 200 && h.Get("Cache-Control") == "no-store" && bytes.Equal(raw, expected[i])
								}
							})
						}
						ready.Wait()
						before := detailCounters(b, site, addr)
						b.ReportAllocs()
						b.ResetTimer()
						close(start)
						done.Wait()
						b.StopTimer()
						after := detailCounters(b, site, addr)
						for _, key := range []string{"db-read", "hit", "load", "bypass"} {
							b.ReportMetric(float64(after[key]-before[key]), key)
						}
						n := 0
						for _, ok := range passed {
							if ok {
								n++
							}
						}
						b.ReportMetric(float64(b.N-n), "failed")
						capacityDistribution(b, elapsed, "")
						capacityResults(b, n)
					})
				}
			}
		})
	}
}
