package videosearch_test

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/api"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch"
)

type searchChannel struct {
	t        *testing.T
	deadline time.Time
	starts   int
	failed   []bool
	blocked  bool
}

func (g *searchChannel) Open(d dependency.Descriptor, _ dependency.Policy) (dependency.Gate, error) {
	if d.Purpose != "video.index" {
		g.t.Fatal("unrelated dependency channel")
	}
	return g, nil
}

func (g *searchChannel) Begin(ctx context.Context) (context.Context, func(bool), error) {
	g.starts++
	if g.blocked {
		return nil, nil, errors.New("unavailable")
	}
	ctx, cancel := context.WithDeadline(ctx, g.deadline)
	return ctx, func(failed bool) { g.failed = append(g.failed, failed); cancel() }, nil
}

type searchTransport func(*http.Request) (*http.Response, error)

func (f searchTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestLogicalGateCoversMetadataFailoverAndAcknowledgement(t *testing.T) {
	g := &searchChannel{t: t, deadline: time.Now().Add(3 * time.Second)}
	var metadata, searches, writes, removals int
	var discoveryHosts []string
	h := &http.Client{Transport: searchTransport(func(r *http.Request) (*http.Response, error) {
		if deadline, ok := r.Context().Deadline(); !ok || !deadline.Equal(g.deadline) {
			t.Fatal("request escaped shared channel deadline")
		}
		if user, pass, ok := r.BasicAuth(); !ok || user != "fixture" || pass != "synthetic" {
			t.Fatal("configured node credentials missing")
		}
		status, payload := http.StatusOK, ""
		switch r.URL.Path {
		case "/_resolve/index/search-*-video-elasticsearch":
			metadata++
			discoveryHosts = append(discoveryHosts, r.URL.Host)
			if metadata == 1 {
				status = http.StatusServiceUnavailable
			} else {
				payload = `{"indices":[{"name":"catalog"}]}`
			}
		case "/catalog/_search":
			searches++
			payload = `{"hits":{"hits":[]}}`
		case "/catalog/_doc/1":
			writes++
			payload = `{"result":"unacknowledged"}`
		case "/catalog/_delete_by_query":
			removals++
			payload = `{"deleted":1}`
		default:
			t.Fatal("unexpected operation", r.URL.Path)
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(payload)), Request: r}, nil
	})}
	cfg, err := videosearch.LoadAccess(t.Context(), section{"ELASTICSEARCH_CLUSTER_HOST": "https://a.example.test,https://b.example.test", "ELASTICSEARCH_ADMIN_USERNAME": "fixture", "ELASTICSEARCH_ADMIN_PASSWORD": "synthetic"})
	if err != nil {
		t.Fatal(err)
	}
	ports, err := videosearch.BindSearch(videosearch.Inputs{Settings: cfg, Client: h, Gates: g})
	reader, writer := ports.Candidates, ports.Projections
	if err != nil {
		t.Fatal(err)
	}
	if _, err = reader.Candidates(t.Context(), api.Query{Keyword: "fixture"}); err != nil {
		t.Fatal(err)
	}
	if err = writer.Publish(t.Context(), api.Projection{VideoID: 1}); err == nil {
		t.Fatal("incomplete upstream acknowledgement was accepted")
	}
	if err = writer.Delete(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	if err = writer.Publish(t.Context(), api.Projection{VideoID: 1, Title: []byte("invalid")}); err == nil {
		t.Fatal("invalid posting document was accepted")
	}
	g.blocked = true
	if _, err = reader.Candidates(t.Context(), api.Query{Keyword: "fixture"}); err == nil {
		t.Fatal("closed channel sent a request")
	}
	if g.starts != 5 || !slices.Equal(g.failed, []bool{false, true, false, false}) || searches != 1 || writes != 1 || removals != 1 ||
		len(discoveryHosts) != 2 || discoveryHosts[0] == discoveryHosts[1] {
		t.Fatal("logical admission, failover or acknowledgement count changed")
	}
}

func TestTotalBudgetStopsSecondNodeAndNextOperationRecovers(t *testing.T) {
	g := &searchChannel{t: t, deadline: time.Now().Add(150 * time.Millisecond)}
	attempts := 0
	h := &http.Client{Transport: searchTransport(func(r *http.Request) (*http.Response, error) {
		attempts++
		if attempts == 2 {
			select {
			case <-r.Context().Done():
				return nil, r.Context().Err()
			case <-time.After(2 * time.Second):
				t.Fatal("second node never saw its remaining logical budget expire")
			}
		}
		status := http.StatusOK
		if attempts == 1 {
			status = http.StatusServiceUnavailable
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"hits":{"hits":[]}}`)), Request: r}, nil
	})}
	cfg, err := videosearch.LoadAccess(t.Context(), section{"ELASTICSEARCH_CLUSTER_HOST": "https://a.example.test,https://b.example.test", "ELASTICSEARCH_ADMIN_USERNAME": "fixture", "ELASTICSEARCH_ADMIN_PASSWORD": "synthetic", "ELASTICSEARCH_VIDEO_INDEX": "catalog"})
	if err != nil {
		t.Fatal(err)
	}
	ports, err := videosearch.BindSearch(videosearch.Inputs{Settings: cfg, Client: h, Gates: g})
	reader := ports.Candidates
	if err != nil {
		t.Fatal(err)
	}
	if _, err = reader.Candidates(t.Context(), api.Query{Keyword: "fixture"}); !errors.Is(err, context.DeadlineExceeded) || attempts != 2 {
		t.Fatal("total budget did not bound the second attempt", attempts, err)
	}
	g.deadline = time.Now().Add(time.Second)
	if _, err = reader.Candidates(t.Context(), api.Query{Keyword: "fixture"}); err != nil || attempts != 3 || !slices.Equal(g.failed, []bool{true, false}) {
		t.Fatal("fresh logical operation did not recover", attempts, err)
	}
}
