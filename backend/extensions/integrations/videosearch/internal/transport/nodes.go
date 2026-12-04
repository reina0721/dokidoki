package transport

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/elastic/elastic-transport-go/v8/elastictransport"
)

// Each node gets its own request timeout, including reading the response body.
type searchNodeClient struct{ http.Client }

func (c *searchNodeClient) RoundTrip(r *http.Request) (*http.Response, error) { return c.Do(r) }

func New(hosts, user, password string, transport http.RoundTripper) *elastictransport.Client {
	if user == "" || password == "" {
		return nil
	}
	nodes := endpoints(hosts)
	if len(nodes) == 0 {
		return nil
	}
	retry := elastictransport.WithDisableRetry()
	if len(nodes) > 1 {
		retry = elastictransport.WithRetry(len(nodes)-1, 502, 503, 504)
	}
	node := &searchNodeClient{http.Client{
		Transport:     transport,
		Timeout:       8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	client, err := elastictransport.NewClient(
		elastictransport.WithURLs(nodes...), elastictransport.WithBasicAuth(user, password),
		elastictransport.WithTransport(node), retry,
		elastictransport.WithRetryOnError(func(r *http.Request, _ error) bool { return r.Context().Err() == nil }),
	)
	if err != nil {
		return nil
	}
	return client
}

func endpoints(hosts string) []*url.URL {
	var nodes []*url.URL
	for raw := range strings.SplitSeq(hosts, ",") {
		h := strings.TrimSpace(raw)
		if h == "" {
			continue
		}
		if !strings.Contains(h, "://") {
			h = "https://" + h
		}
		u, err := url.Parse(strings.TrimRight(h, "/"))
		if err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil && u.Fragment == "" && u.RawQuery == "" {
			nodes = append(nodes, u)
		}
	}
	return nodes
}
