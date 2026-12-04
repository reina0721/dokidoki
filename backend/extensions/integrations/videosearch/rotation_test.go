package videosearch_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/api"
	"github.com/reina0721/dokidoki/backend/tests/support/credentialtest"
)

func TestFirstScopedWriteUsesReadersDiscoveredIndex(t *testing.T) {
	var metadata, reads, writes atomic.Int32
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, _, _ := r.BasicAuth()
		switch {
		case r.Method == "GET" && r.URL.Path == "/_resolve/index/search-*-video-elasticsearch" && user == "reader":
			metadata.Add(1)
			fmt.Fprint(w, `{"indices":[{"name":"catalog"}]}`)
		case r.Method == "POST" && r.URL.Path == "/catalog/_search" && user == "reader":
			reads.Add(1)
			fmt.Fprint(w, `{"hits":{"hits":[]}}`)
		case r.Method == "PUT" && r.URL.Path == "/catalog/_doc/5" && user == "writer":
			writes.Add(1)
			fmt.Fprint(w, `{"result":"updated"}`)
		default:
			t.Error("operation used the wrong target or principal")
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer upstream.Close()
	cfg, err := videosearch.LoadAccess(t.Context(), section{"ELASTICSEARCH_CLUSTER_HOST": upstream.URL, "ELASTICSEARCH_READ_USERNAME": "reader", "ELASTICSEARCH_READ_PASSWORD": "fixture-read", "ELASTICSEARCH_WRITE_USERNAME": "writer", "ELASTICSEARCH_WRITE_PASSWORD": "fixture-write"})
	if err != nil {
		t.Fatal(err)
	}
	ports, err := videosearch.BindSearch(videosearch.Inputs{Settings: cfg, Client: upstream.Client()})
	r, w := ports.Candidates, ports.Projections
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Publish(t.Context(), api.Projection{VideoID: 5}); err != nil {
		t.Fatal("first write failed")
	}
	if _, err := r.Candidates(t.Context(), api.Query{Keyword: "keyword"}); err != nil {
		t.Fatal("search failed")
	}
	if metadata.Load() != 1 || reads.Load() != 1 || writes.Load() != 1 {
		t.Fatal("scoped channels did not share the target index")
	}
}

func TestScopedCredentialsRequireCompletePairs(t *testing.T) {
	keys := []string{"ELASTICSEARCH_READ_USERNAME", "ELASTICSEARCH_READ_PASSWORD", "ELASTICSEARCH_WRITE_USERNAME", "ELASTICSEARCH_WRITE_PASSWORD"}
	for _, missing := range keys {
		input := section{}
		for _, key := range keys {
			if key != missing {
				input[key] = "private-synthetic-fixture"
			}
		}
		_, err := videosearch.LoadAccess(t.Context(), input)
		if err == nil || !strings.Contains(err.Error(), missing) || strings.Contains(err.Error(), "private-synthetic-fixture") {
			t.Fatalf("invalid split must identify only the missing key %s", missing)
		}
	}
}

func TestScopedCredentialsRotateWithPurposeLimitedOperations(t *testing.T) {
	window := credentialtest.New()
	var total, allowed atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		total.Add(1)
		user, password, ok := r.BasicAuth()
		var permission, payload string
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/catalog/_search":
			permission = "reader"
			payload = `{"hits":{"hits":[]}}`
		case r.Method == http.MethodPut && r.URL.Path == "/catalog/_doc/7" && r.URL.Query().Get("refresh") == "true":
			permission = "writer"
			payload = `{"result":"updated"}`
		case r.Method == http.MethodPost && r.URL.Path == "/catalog/_delete_by_query" && r.URL.Query().Get("refresh") == "true":
			permission = "writer"
			payload = `{"deleted":1}`
		default:
			t.Error("unexpected operation")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		generation, valid := strings.CutSuffix(password, "-"+permission)
		if !ok || user != permission || !valid || !window.Accept(generation) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		allowed.Add(1)
		fmt.Fprint(w, payload)
	}))
	defer server.Close()
	bind := func(generation string) (api.CandidateReader, api.ProjectionWriter) {
		input := &tracedSection{values: section{"ELASTICSEARCH_CLUSTER_HOST": server.URL, "ELASTICSEARCH_VIDEO_INDEX": "catalog", "ELASTICSEARCH_READ_USERNAME": "reader", "ELASTICSEARCH_READ_PASSWORD": generation + "-reader", "ELASTICSEARCH_WRITE_USERNAME": "writer", "ELASTICSEARCH_WRITE_PASSWORD": generation + "-writer"}}
		cfg, err := videosearch.LoadAccess(t.Context(), input)
		if err != nil {
			t.Fatal("could not load scoped configuration")
		}
		if slices.Contains(input.keys, "ELASTICSEARCH_ADMIN_USERNAME") || slices.Contains(input.keys, "ELASTICSEARCH_ADMIN_PASSWORD") {
			t.Fatal("scoped configuration consulted legacy credentials")
		}
		ports, err := videosearch.BindSearch(videosearch.Inputs{Settings: cfg, Client: server.Client()})
		read, write := ports.Candidates, ports.Projections
		if err != nil {
			t.Fatal("could not bind fixture")
		}
		if _, ok := read.(api.ProjectionWriter); ok {
			t.Fatal("search facade exposes writes")
		}
		if _, ok := write.(api.CandidateReader); ok {
			t.Fatal("writer facade exposes reads")
		}
		return read, write
	}
	oldRead, oldWrite := bind(window.Old)
	newRead, newWrite := bind(window.New)
	window.Exercise(t, func() error { _, err := oldRead.Candidates(t.Context(), api.Query{Keyword: "sample"}); return err }, func() error { _, err := newRead.Candidates(t.Context(), api.Query{Keyword: "sample"}); return err })
	window.Exercise(t, func() error { return oldWrite.Publish(t.Context(), api.Projection{VideoID: 7}) }, func() error { return newWrite.Publish(t.Context(), api.Projection{VideoID: 7}) })
	window.Exercise(t, func() error { return oldWrite.Delete(t.Context(), 7) }, func() error { return newWrite.Delete(t.Context(), 7) })
	if total.Load() != 18 || allowed.Load() != 12 {
		t.Fatalf("attempts=%d authorized=%d", total.Load(), allowed.Load())
	}
}
