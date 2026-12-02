package compat_test

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testsupport"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"github.com/reina0721/dokidoki/backend/tests/support/readcapacity"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// Both failures occur in a complete-list response whose preceding records
// can be decoded and encoded successfully.
func TestCompleteListFailureIsAtomic(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, time.Minute)
	token := rand.Text()
	readcapacity.Seed(t, ctx, db, token)
	site := fixtures.Start(t, "dev", db)
	cookies := "uuid=" + readcapacity.Actor + ";uid=7;token=" + token
	if _, err := db.Collection("favorites").InsertOne(ctx, bson.M{"favoritesId": 2048, "creator": 7, "favoritesBio": math.NaN()}); err != nil {
		t.Fatal("seed encoding failure")
	}
	if _, err := db.Collection("browsing-histories").InsertOne(ctx, bson.M{"uid": 7, "UUID": readcapacity.Actor, "category": "video", "id": "legacy-text-id"}); err != nil {
		t.Fatal("seed projection failure")
	}
	for _, tc := range []struct{ path, body string }{
		{"/favorites", ""},
		{"/history/filter", `{"success":false,"message":"获取用户浏览历史时出错，获取用户浏览历史数据失败"}` + "\n"},
	} {
		status, h, raw, err := testsupport.RequestWithHeaders(ctx, site.Client(), site.URL, http.MethodGet, tc.path, "", cookies)
		if err != nil || status != 200 || h.Get("Cache-Control") != "no-store" || h.Get("Content-Type") != "application/json; charset=utf-8" || string(raw) != tc.body {
			t.Fatalf("partial list or different failure response for %s: status=%d bytes=%d", tc.path, status, len(raw))
		}
	}
}

// BenchmarkCompleteFolderGrowth varies the output cardinality while keeping
// the collection size and response schema fixed.
func BenchmarkCompleteFolderGrowth(b *testing.B) {
	ctx, db := mongotest.MongoDatabase(b, 0)
	token := rand.Text()
	readcapacity.Seed(b, ctx, db, token)
	site := fixtures.StartWithConfig(b, "dev", db, nil)
	cookies := "uid=7;token=" + token
	for _, n := range []int{128, 512, 1024} {
		if _, err := db.Collection("favorites").UpdateMany(ctx, bson.M{"favoritesId": bson.M{"$lte": n}}, bson.M{"$set": bson.M{"creator": 7}}); err != nil {
			b.Fatal("could not prepare folder workload")
		}
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			call := func() []byte {
				status, raw, err := testsupport.Request(b.Context(), site.Client(), site.URL, http.MethodGet, "/favorites", "", cookies)
				if err != nil || status != http.StatusOK {
					b.Fatal("folder request failed")
				}
				return raw
			}
			first := call()
			var body struct {
				Success bool
				Result  []json.RawMessage
			}
			if json.Unmarshal(first, &body) != nil || !body.Success || len(body.Result) != n {
				b.Fatal("full folder result differs")
			}
			fingerprint := sha256.Sum256(first)
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				if sha256.Sum256(call()) != fingerprint {
					b.Fatal("folder list changed")
				}
			}
			b.StopTimer()
			b.ReportMetric(float64(len(first)), "wire-B/op")
		})
	}
}

// BenchmarkCompleteReadCapacity measures complete reply encoding through the
// release and client body read. Semantic validation runs before measurement.
func BenchmarkCompleteReadCapacity(b *testing.B) {
	ctx, db := mongotest.MongoDatabase(b, 0)
	token := rand.Text()
	readcapacity.Seed(b, ctx, db, token)
	site := fixtures.StartWithConfig(b, "dev", db, nil)
	cookies := "uuid=" + readcapacity.Actor + ";uid=7;token=" + token
	for _, s := range readcapacity.Scenarios() {
		b.Run(s.Name, func(b *testing.B) {
			call := func() []byte {
				status, raw, err := testsupport.Request(b.Context(), site.Client(), site.URL, http.MethodGet, s.Path, "", cookies)
				if err != nil || status != http.StatusOK {
					b.Fatal("read workload failed")
				}
				return raw
			}
			first := call()
			if err := s.Check(first); err != nil {
				b.Fatal(err)
			}
			fingerprint := sha256.Sum256(first)
			elapsed := make([]time.Duration, b.N)
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				start := b.Elapsed()
				raw := call()
				elapsed[i] = b.Elapsed() - start
				if sha256.Sum256(raw) != fingerprint {
					b.Fatal("wire result changed during read workload")
				}
			}
			b.StopTimer()
			b.ReportMetric(float64(len(first)), "wire-B/op")
			capacityDistribution(b, elapsed, "")
		})
	}
}
