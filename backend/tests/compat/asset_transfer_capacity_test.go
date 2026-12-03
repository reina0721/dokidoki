package compat_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type zeroMedia struct{}

func (zeroMedia) Read(b []byte) (int, error) { clear(b); return len(b), nil }

func TestMediaDirectDataPlaneCapacity(t *testing.T) {
	if dbName, child := os.LookupEnv("MEDIA_CONTROL_DATABASE"); child {
		serveMediaControl(t, dbName)
		return
	}
	ctx, db := mongotest.MongoDatabase(t, 2*time.Minute)
	if _, e := db.Collection("user-auths").InsertOne(ctx, bson.M{"uid": 6, "UUID": "media", "token": "demo", "email": "media@example.test", "emailLowerCase": "media@example.test", "roles": bson.A{"writer"}}); e != nil {
		t.Fatal(e)
	}
	if _, e := db.Collection("rbac-roles").InsertOne(ctx, bson.M{"roleName": "writer", "apiPathPermissions": bson.A{"/video/tus"}}); e != nil {
		t.Fatal(e)
	}
	var offset, apiUpstreamBody atomic.Int64
	var direct, creates atomic.Int32
	var endpoint string
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == "/create" {
			if r.Header.Get("Authorization") != "Bearer fixture" {
				t.Error("missing signing identity")
			}
			n, e := io.Copy(io.Discard, r.Body)
			if e != nil {
				t.Error(e)
			}
			apiUpstreamBody.Add(n)
			creates.Add(1)
			offset.Store(0)
			w.Header().Set("Location", endpoint+"/upload")
			w.WriteHeader(201)
			return
		}
		if r.URL.Path != "/upload" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("invalid direct upload credentials")
			w.WriteHeader(403)
			return
		}
		direct.Add(1)
		if r.Method == "HEAD" {
			w.Header().Set("Upload-Offset", strconv.FormatInt(offset.Load(), 10))
			w.WriteHeader(200)
			return
		}
		from, e := strconv.ParseInt(r.Header.Get("Upload-Offset"), 10, 64)
		if r.Method != "PATCH" || e != nil || from != offset.Load() {
			w.WriteHeader(409)
			return
		}
		n, e := io.Copy(io.Discard, r.Body)
		offset.Add(n)
		if e != nil {
			return
		}
		w.Header().Set("Upload-Offset", strconv.FormatInt(offset.Load(), 10))
		w.Header().Set("stream-media-id", "remote-only")
		w.WriteHeader(204)
	}))
	defer peer.Close()
	endpoint = peer.URL
	control := controlProcess(t, db.Name(), endpoint)
	var controlBytes []int64
	var heaps []uint64
	for _, size := range []int64{1 << 30 / 10, 1 << 30} {
		grant := control(size)
		loc := grant.Location
		if grant.Code != 200 || grant.Body != "true" || loc != endpoint+"/upload" {
			t.Fatalf("control result %d %q", grant.Code, grant.Body)
		}
		controlBytes = append(controlBytes, grant.RequestBytes)
		before := control(-2)
		call := func(method string, from, n int64, want int) http.Header {
			t.Helper()
			req, e := http.NewRequestWithContext(ctx, method, loc, io.LimitReader(zeroMedia{}, n))
			if e != nil {
				t.Fatal(e)
			}
			if n == 0 {
				req.Body = http.NoBody
			}
			req.ContentLength = n
			req.Header.Set("Upload-Offset", strconv.FormatInt(from, 10))
			response, e := peer.Client().Do(req)
			if e != nil {
				t.Fatal(e)
			}
			defer response.Body.Close()
			if response.StatusCode != want {
				t.Fatal("direct transfer", method, from, n, response.StatusCode, want)
			}
			return response.Header
		}
		const first = int64(8 << 20)
		call("PATCH", 0, first, 204)
		call("PATCH", 0, 0, 409)
		if call("HEAD", 0, 0, 200).Get("Upload-Offset") != strconv.FormatInt(first, 10) {
			t.Fatal("resume offset changed")
		}
		mid := control(-1)
		finished := call("PATCH", first, size-first, 204)
		if finished.Get("stream-media-id") != "remote-only" || offset.Load() != size {
			t.Fatal("provider did not receive the complete object")
		}
		after := control(-1)
		heaps = append(heaps, after.Total-before.Total)
		t.Logf("object_bytes=%d api_request_bytes=%d provider_control_bytes=%d api_rss_bytes=%v api_heap_bytes=%v api_allocated_bytes=%d api_gc_cycles=%d direct_offset=%d", size, grant.RequestBytes, apiUpstreamBody.Load(), []uint64{before.RSS, mid.RSS, after.RSS}, []uint64{before.Heap, mid.Heap, after.Heap}, heaps[len(heaps)-1], after.GC-before.GC, offset.Load())
	}
	if creates.Load() != 2 || direct.Load() != 8 || apiUpstreamBody.Load() != 0 || controlBytes[0] != 0 || controlBytes[1] != 0 || heaps[1] > heaps[0]+16<<20 {
		t.Fatalf("media payload reached the control plane: creates=%d direct=%d control=%v heap=%v", creates.Load(), direct.Load(), controlBytes, heaps)
	}
	for _, size := range []int64{1 << 30 / 10, 1 << 30} {
		if n, e := db.Collection("media-asset-reservations").CountDocuments(ctx, bson.M{"purpose": "video-stream", "status": "issued", "declaredBytes": size, "correlation": "unknown"}); e != nil || n != 1 {
			t.Fatal("direct transfer produced an unverified completion", fmt.Sprint(n), e)
		}
	}
}
