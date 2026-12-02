package api_test

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/elasticvideo"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/elasticvideo/api"
)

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
	for _, s := range []elasticvideo.Settings{
		{Hosts: "https://test.invalid", User: "name"},
		{Hosts: "https://test.invalid", Password: "secret"},
		{Hosts: "ftp://test.invalid, https://u:p@test.invalid/path, https://test.invalid?query=x", User: "name", Password: "secret"},
	} {
		var r api.Reader
		r, _, err := elasticvideo.Register(s, client)
		if err != nil || r.Enabled() {
			t.Fatalf("unconfigured index enabled: %v", err)
		}
		if ids, err := r.Search(t.Context(), "term"); ids != nil || err == nil {
			t.Fatalf("unconfigured: ids %v err %v", ids, err)
		}
	}
	if tr.calls.Load() != 0 {
		t.Fatal("unconfigured index performed HTTP")
	}
	r, _, err := elasticvideo.Register(elasticvideo.Settings{Hosts: "https://test.invalid", User: "name", Password: "secret", Index: "configured"}, client)
	if err != nil || !r.Enabled() {
		t.Fatal("configured index unavailable", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = r.Search(ctx, "term"); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled search", err)
	}
	if tr.calls.Load() > 1 {
		t.Fatalf("retried cancelled or unconfigured request %d times", tr.calls.Load())
	}
}
