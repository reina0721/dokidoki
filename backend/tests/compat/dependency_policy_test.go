package compat_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
)

// A busy search channel must preserve video search's failure contract and
// leave the independent primary readiness check available.
func TestServerfullIsolatesSearchConcurrency(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	var calls atomic.Int32
	entered, release := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	search := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(entered)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		_, _ = io.WriteString(w, `{"hits":{"hits":[]}}`)
	}))
	t.Cleanup(search.Close)
	srv := fixtures.StartWithConfig(t, "dev", db, map[string]string{
		"ELASTICSEARCH_CLUSTER_HOST": search.URL, "ELASTICSEARCH_ADMIN_USERNAME": "index",
		"ELASTICSEARCH_ADMIN_PASSWORD": "fixture", "ELASTICSEARCH_VIDEO_INDEX": "videos",
		"DEPENDENCY_ELASTICVIDEO_POLICY": `{"maxInFlight":1}`,
	})
	t.Cleanup(unblock)
	type result struct {
		status int
		body   []byte
		err    error
	}
	fetch := func(ctx context.Context, path string) result {
		req, err := http.NewRequestWithContext(ctx, "GET", srv.URL+path, nil)
		if err != nil {
			return result{err: err}
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			return result{err: err}
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		return result{resp.StatusCode, body, err}
	}
	assertSearch := func(r result, ok bool, message string) {
		t.Helper()
		var reply struct {
			Success *bool
			Message string
		}
		if r.err != nil || r.status != 200 || json.Unmarshal(r.body, &reply) != nil || reply.Success == nil || *reply.Success != ok || reply.Message != message {
			t.Fatalf("unexpected search response: status=%d body=%s err=%v", r.status, r.body, r.err)
		}
	}
	const path = "/video/search?keyword=bounded"
	first := make(chan result, 1)
	go func() { first <- fetch(ctx, path) }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	assertSearch(fetch(ctx, path), false, "使用关键字搜索视频失败，搜索失败")
	ready := fetch(ctx, "/readyz")
	if ready.err != nil || ready.status != 200 || string(ready.body) != `{"status":"ready"}` || calls.Load() != 1 {
		t.Fatalf("busy dependency affected readiness or issued a second search: %+v, calls=%d", ready, calls.Load())
	}
	unblock()
	assertSearch(<-first, true, "使用关键字搜索视频成功，但搜索结果为空")
	assertSearch(fetch(ctx, path), true, "使用关键字搜索视频成功，但搜索结果为空")
	if calls.Load() != 2 {
		t.Fatal("unexpected number of upstream calls", calls.Load())
	}
}
