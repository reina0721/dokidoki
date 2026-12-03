package compat_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testsupport"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"net/http"
	"runtime"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

// A fresh, warmed process per external sample permits OS working-set inspection.
// Heap samples include the in-process HTTPS client, response body and observers.
func TestCompleteListBudgetGrowthAndWireDigest(t *testing.T) {
	for _, n := range []int{128, 512, 1024, 2048} {
		t.Run(strconv.Itoa(n), func(t *testing.T) { testListGrowth(t, n) })
	}
}

func testListGrowth(t *testing.T, n int) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	const cookie = "uuid=member;uid=7;token=current"
	insertContentRow(t, ctx, db, "user-auths", bson.M{"UUID": "member", "uid": 7, "token": "current"})
	insertContentRow(t, ctx, db, "user-infos", bson.M{"UUID": "owner", "uid": 8, "username": "owner"})
	direct := fixtures.StartWithConfig(t, "dev", db, map[string]string{"WEBPOLICY_LIST_ACTIVE": "0"})
	bounded := fixtures.StartWithConfig(t, "dev", db, map[string]string{"WEBPOLICY_LIST_ACTIVE": "1", "WEBPOLICY_LIST_WAITING": "1"})
	folders, histories, videos := make([]any, 0, n), make([]any, 0, n), make([]any, 0, n)
	for i := 1; i <= n; i++ {
		folders = append(folders, bson.M{"_id": coldID(int64(i)), "creator": 7, "favoritesId": i, "favoritesTitle": fmt.Sprintf("folder-%d", i)})
		histories = append(histories, bson.M{"_id": coldID(int64(i)), "uid": 7, "UUID": "member", "category": "video", "id": strconv.Itoa(i), "lastUpdateDateTime": i})
		videos = append(videos, bson.M{"_id": coldID(int64(i)), "videoId": i, "title": "capacity", "uploaderId": 8, "uploaderUUID": "owner", "pendingReview": false, "uploadDate": i})
	}
	for col, rows := range map[string][]any{"favorites": folders, "videos": videos, "browsing-histories": histories} {
		if _, err := db.Collection(col).InsertMany(ctx, rows); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"/favorites", "/history/filter"} {
		t.Run(path[1:], func(t *testing.T) {
			status, raw, err := testsupport.Request(t.Context(), direct.Client(), direct.URL, "GET", path, "", cookie)
			if err != nil || status != http.StatusOK {
				t.Fatal(status, err)
			}
			var result struct {
				Success bool
				Result  []json.RawMessage
			}
			if json.Unmarshal(raw, &result) != nil || !result.Success || len(result.Result) != n {
				t.Fatalf("expected %d rows, got %d", n, len(result.Result))
			}
			digest := sha256.Sum256(raw)
			runtime.GC()
			var start runtime.MemStats
			runtime.ReadMemStats(&start)
			stop, stopped := make(chan struct{}), make(chan struct{})
			var peak atomic.Uint64
			peak.Store(start.HeapAlloc)
			go func() {
				defer close(stopped)
				tick := time.NewTicker(time.Millisecond)
				defer tick.Stop()
				for {
					select {
					case <-stop:
						return
					case <-tick.C:
						var m runtime.MemStats
						runtime.ReadMemStats(&m)
						if m.HeapAlloc > peak.Load() {
							peak.Store(m.HeapAlloc)
						}
					}
				}
			}()
			code, headers, actual, e := testsupport.RequestWithHeaders(t.Context(), bounded.Client(), bounded.URL, "GET", path, "", cookie)
			close(stop)
			<-stopped
			var end runtime.MemStats
			runtime.ReadMemStats(&end)
			high := max(peak.Load(), end.HeapAlloc)
			if e != nil || code != 200 || headers.Get("Cache-Control") != "no-store" || !bytes.Equal(raw, actual) {
				t.Fatal("bounded response differs from the strict reader", code, e)
			}
			t.Logf("rows=%d bytes=%d sha256=%x heap-live-delta=%d allocated=%d", n, len(raw), digest, high-start.HeapAlloc, end.TotalAlloc-start.TotalAlloc)
		})
	}
}
