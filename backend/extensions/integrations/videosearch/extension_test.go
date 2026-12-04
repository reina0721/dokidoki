package videosearch_test

import (
	"context"
	"errors"
	"fmt"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/api"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/transport"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch"
)

type section map[string]string

func (s section) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }

func TestIndexNameConfiguration(t *testing.T) {
	for _, bad := range []string{"a,b", "*", "?", "_hidden", "x#name", "two words", "a/b", `a\b`, ".", ".."} {
		_, err := transport.Load(t.Context(), section{"ELASTICSEARCH_VIDEO_INDEX": bad})
		var field *configport.FieldError
		if !errors.As(err, &field) || field.Field != "ELASTICSEARCH_VIDEO_INDEX" {
			t.Errorf("index %q: %v", bad, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := transport.Load(ctx, section{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestRegistrationBorrowsTransportAndCachesPerInstance(t *testing.T) {
	var metadata, hits, writes, removals atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/_resolve/index/search-*-video-elasticsearch":
			metadata.Add(1)
			fmt.Fprint(w, `{"aliases":[{"name":"pinned-video"}]}`)
		case "/pinned-video/_search":
			hits.Add(1)
			fmt.Fprint(w, `{"hits":{"hits":[]}}`)
		case "/pinned-video/_doc/3":
			writes.Add(1)
			fmt.Fprint(w, `{"result":"updated"}`)
		case "/pinned-video/_delete_by_query":
			removals.Add(1)
			fmt.Fprint(w, `{"deleted":1,"failures":[]}`)
		default:
			t.Error(r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s, err := videosearch.LoadAccess(t.Context(), section{"ELASTICSEARCH_CLUSTER_HOST": srv.URL, "ELASTICSEARCH_ADMIN_USERNAME": "test", "ELASTICSEARCH_ADMIN_PASSWORD": "test"})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		ports, err := videosearch.BindSearch(videosearch.Inputs{Settings: s, Client: srv.Client()})
		reader, writer := ports.Candidates, ports.Projections
		if err != nil || !reader.Enabled() || !writer.Enabled() {
			t.Fatal(err)
		}
		for range 2 {
			ids, err := reader.Candidates(t.Context(), api.Query{Keyword: "search"})
			if err != nil || ids.IDs == nil || len(ids.IDs) != 0 {
				t.Fatalf("ids %v err %v", ids, err)
			}
		}
		if err := writer.Publish(t.Context(), api.Projection{VideoID: 3}); err != nil {
			t.Fatal(err)
		}
		if err := writer.Delete(t.Context(), 3); err != nil {
			t.Fatal(err)
		}
	}
	if metadata.Load() != 2 || hits.Load() != 4 || writes.Load() != 2 || removals.Load() != 2 {
		t.Errorf("metadata=%d search=%d put=%d delete=%d", metadata.Load(), hits.Load(), writes.Load(), removals.Load())
	}
}

type tracedSection struct {
	keys   []string
	values section
}

func (s *tracedSection) Lookup(key string) (string, bool) {
	s.keys = append(s.keys, key)
	return s.values.Lookup(key)
}

func TestLoadLooksUpOnlyElasticsearchKeys(t *testing.T) {
	keys := []string{"ELASTICSEARCH_CLUSTER_HOST", "ELASTICSEARCH_ADMIN_USERNAME", "ELASTICSEARCH_ADMIN_PASSWORD", "ELASTICSEARCH_VIDEO_INDEX"}
	for _, values := range []section{{}, {keys[0]: "node", keys[1]: "u", keys[2]: "p", keys[3]: "catalog"}} {
		input := &tracedSection{values: values}
		cfg, err := transport.Load(t.Context(), input)
		want := transport.Settings{Hosts: values[keys[0]], User: values[keys[1]], Password: values[keys[2]], Index: values[keys[3]]}
		if err != nil || cfg != want || !slices.Equal(keys, input.keys) {
			t.Fatalf("incorrect settings or lookups: %v, keys %v", err, input.keys)
		}
	}
}
