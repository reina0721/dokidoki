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
	return NewOptionalAuth(hosts, user, password, transport)
}

// NewOptionalAuth constructs an elastictransport client allowing optional BasicAuth
// for topology-managed Elasticsearch/OpenSearch endpoints.
func NewOptionalAuth(hosts, user, password string, transport http.RoundTripper) *elastictransport.Client {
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
	opts := []elastictransport.Option{
		elastictransport.WithURLs(nodes...),
		elastictransport.WithTransport(node),
		retry,
		elastictransport.WithRetryOnError(func(r *http.Request, _ error) bool { return r.Context().Err() == nil }),
	}
	if user != "" {
		opts = append(opts, elastictransport.WithBasicAuth(user, password))
	}
	client, err := elastictransport.NewClient(opts...)
	if err != nil {
		return nil
	}
	return client
}
