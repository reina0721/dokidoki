package compat_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testsupport"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/bcrypt"
)

// BenchmarkFoundationCapacity measures sequential requests at the full TLS listener.
// Use a fixed -benchtime=100x for repeatable nearest-rank percentile sample sizes.
func BenchmarkFoundationCapacity(b *testing.B) {
	ctx, db := mongotest.MongoDatabase(b, 0)
	const email = "reader@example.test"
	const password = "fixture-client-hash"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 8)
	if err != nil {
		b.Fatal(err)
	}
	seed := func(collection string, row bson.M) {
		b.Helper()
		if _, err := db.Collection(collection).InsertOne(ctx, row); err != nil {
			b.Fatal(err)
		}
	}
	seed("user-auths", bson.M{"UUID": "reader", "uid": int64(1), "token": "session", "userDataBootstrapHint": "hint", "email": email, "emailLowerCase": email, "passwordHashHash": string(hash)})
	seed("user-infos", bson.M{"UUID": "author", "uid": int64(2), "username": "author"})
	for i, title := range []string{"visible", "spoiler"} {
		seed("videos", bson.M{"videoId": int64(i + 1), "title": title, "uploaderUUID": "author", "uploaderId": int64(2), "pendingReview": false, "uploadDate": i + 1})
	}
	seed("blocklists", bson.M{"type": "keyword", "operatorUUID": "reader", "value": "spoiler"})

	var searches atomic.Int64
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/catalog/_search" {
			http.NotFound(w, r)
			return
		}
		searches.Add(1)
		fmt.Fprint(w, `{"hits":{"hits":[]}}`)
	}))
	b.Cleanup(peer.Close)
	config := map[string]string{"ELASTICSEARCH_CLUSTER_HOST": peer.URL, "ELASTICSEARCH_ADMIN_USERNAME": "reader", "ELASTICSEARCH_ADMIN_PASSWORD": "synthetic", "ELASTICSEARCH_VIDEO_INDEX": "catalog"}
	site := fixtures.StartWithConfig(b, "dev", db, config)

	b.Run("cold-lifecycle", func(b *testing.B) {
		startup := make([]time.Duration, b.N)
		drain := make([]time.Duration, b.N)
		ok := 0
		b.ReportAllocs()
		b.ResetTimer()
		for i := range b.N {
			start := b.Elapsed()
			fresh, stop := fixtures.Open(b, "dev", db, config)
			status, _, err := testsupport.Request(b.Context(), fresh.Client(), fresh.URL, "GET", "/readyz", "", "")
			ready := b.Elapsed()
			startup[i] = ready - start
			stop()
			drain[i] = b.Elapsed() - ready
			if err == nil && status == http.StatusOK {
				ok++
			}
		}
		b.StopTimer()
		capacityDistribution(b, startup, "cold-ready-")
		capacityDistribution(b, drain, "idle-stop-")
		capacityResults(b, ok)
	})

	type reply struct {
		Success     bool
		Exists      bool
		UUID        string
		VideosCount *int
		Videos      []struct{ Title string }
	}
	for _, tc := range []struct {
		name, method, path, body, cookies string
		valid                             func(reply) bool
	}{
		{"greeting", "GET", "/", "", "", nil},
		{"mongo-email", "GET", "/user/existsCheck?email=reader%40example.test", "", "", func(r reply) bool { return r.Exists }},
		{"home-blocklist", "GET", "/video/home", "", "uid=1; uuid=reader; user-data-bootstrap-hint=hint", func(r reply) bool {
			return r.VideosCount != nil && *r.VideosCount == 1 && len(r.Videos) == 1 && r.Videos[0].Title == "visible"
		}},
		{"bcrypt-login", "POST", "/user/login", `{"email":"reader@example.test","passwordHash":"fixture-client-hash"}`, "", func(r reply) bool { return r.UUID == "reader" }},
		{"local-es", "GET", "/video/search?keyword=fixture", "", "", func(r reply) bool { return r.VideosCount != nil && *r.VideosCount == 0 && len(r.Videos) == 0 }},
	} {
		b.Run(tc.name, func(b *testing.B) {
			call := func() bool {
				status, raw, err := testsupport.Request(b.Context(), site.Client(), site.URL, tc.method, tc.path, tc.body, tc.cookies)
				if err != nil || status != http.StatusOK {
					return false
				}
				if tc.valid == nil {
					return string(raw) == "Hello World"
				}
				var r reply
				return json.Unmarshal(raw, &r) == nil && r.Success && tc.valid(r)
			}
			if !call() {
				b.Fatal("warm-up request failed its response assertion")
			}
			prior := searches.Load()
			elapsed := make([]time.Duration, b.N)
			ok := 0
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				start := b.Elapsed()
				valid := call()
				elapsed[i] = b.Elapsed() - start
				if valid {
					ok++
				}
			}
			b.StopTimer()
			if tc.name == "local-es" && searches.Load()-prior != int64(b.N) {
				b.Fatal("search request count differs from expected upstream calls")
			}
			capacityDistribution(b, elapsed, "")
			capacityResults(b, ok)
		})
	}
}

func capacityDistribution(b *testing.B, elapsed []time.Duration, prefix string) {
	slices.Sort(elapsed)
	for _, p := range []int{50, 95, 99} {
		rank := (p*len(elapsed) + 99) / 100
		b.ReportMetric(float64(elapsed[rank-1]), fmt.Sprintf("%sp%d-ns/op", prefix, p))
	}
}

func capacityResults(b *testing.B, ok int) {
	b.Helper()
	b.ReportMetric(float64(b.N), "attempts")
	b.ReportMetric(float64(ok), "succeeded")
	b.ReportMetric(100*float64(ok)/float64(b.N), "success-%")
	if ok != b.N {
		b.Fatalf("%d/%d samples passed the response assertion", ok, b.N)
	}
}
