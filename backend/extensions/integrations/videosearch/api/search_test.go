package api_test

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/api"
)

type section map[string]string

func (s section) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }

type counter struct{ calls atomic.Int32 }

func (c *counter) RoundTrip(r *http.Request) (*http.Response, error) {
	c.calls.Add(1)
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	return nil, errors.New("unexpected transport call")
}

func TestReaderUnconfiguredAndCancelled(t *testing.T) {
	tr := new(counter)
	client := &http.Client{Transport: tr}
	for _, s := range []section{
		{"ELASTICSEARCH_CLUSTER_HOST": "https://test.invalid", "ELASTICSEARCH_ADMIN_USERNAME": "name"},
		{"ELASTICSEARCH_CLUSTER_HOST": "https://test.invalid", "ELASTICSEARCH_ADMIN_PASSWORD": "secret"},
		{"ELASTICSEARCH_CLUSTER_HOST": "ftp://test.invalid, https://u:p@test.invalid/path, https://test.invalid?query=x", "ELASTICSEARCH_ADMIN_USERNAME": "name", "ELASTICSEARCH_ADMIN_PASSWORD": "secret"},
	} {
		cfg, err := videosearch.LoadAccess(t.Context(), s)
		if err != nil {
			t.Fatal(err)
		}
		ports, err := videosearch.BindSearch(videosearch.Inputs{Settings: cfg, Client: client})
		r := ports.Candidates
		if err != nil || r.Enabled() {
			t.Fatalf("unconfigured index enabled: %v", err)
		}
		if ids, err := r.Candidates(t.Context(), api.Query{Keyword: "term"}); ids.IDs != nil || err == nil {
			t.Fatalf("unconfigured: ids %v err %v", ids, err)
		}
	}
	if tr.calls.Load() != 0 {
		t.Fatal("unconfigured index performed HTTP")
	}
	cfg, err := videosearch.LoadAccess(t.Context(), section{"ELASTICSEARCH_CLUSTER_HOST": "https://test.invalid", "ELASTICSEARCH_ADMIN_USERNAME": "name", "ELASTICSEARCH_ADMIN_PASSWORD": "secret", "ELASTICSEARCH_VIDEO_INDEX": "configured"})
	if err != nil {
		t.Fatal(err)
	}
	ports, err := videosearch.BindSearch(videosearch.Inputs{Settings: cfg, Client: client})
	r := ports.Candidates
	if err != nil || !r.Enabled() {
		t.Fatal("configured index unavailable", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = r.Candidates(ctx, api.Query{Keyword: "term"}); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled search", err)
	}
	if tr.calls.Load() > 1 {
		t.Fatalf("retried cancelled or unconfigured request %d times", tr.calls.Load())
	}
}
