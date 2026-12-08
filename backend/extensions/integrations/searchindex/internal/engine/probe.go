package engine

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

const (
	DriverEmbedded      = "embedded"
	DriverMeilisearch   = "meilisearch"
	DriverElasticsearch = "elasticsearch"
	DriverOpenSearch    = "opensearch"
	defaultProbeTimeout = 5 * time.Second
)

// Probers constructs the connectivity probers contributed by searchindex to storage.probers@1.
func Probers(httpClient *http.Client) []storage.EndpointProber {
	httpProbe := func(ctx context.Context, ep storage.Endpoint) storage.ProbeResult {
		return ProbeSearchHTTP(ctx, ep, httpClient)
	}
	return []storage.EndpointProber{
		{
			ID:      DriverEmbedded,
			Drivers: []string{DriverEmbedded},
			Probe:   ProbeEmbedded,
		},
		{
			ID:      DriverMeilisearch,
			Drivers: []string{DriverMeilisearch},
			Probe:   httpProbe,
		},
		{
			ID:      DriverElasticsearch,
			Drivers: []string{DriverElasticsearch, "es"},
			Probe:   httpProbe,
		},
		{
			ID:      DriverOpenSearch,
			Drivers: []string{DriverOpenSearch},
			Probe:   httpProbe,
		},
	}
}

// ProbeEmbedded reports healthy reachability for the built-in in-memory CJK/Pinyin engine.
func ProbeEmbedded(ctx context.Context, ep storage.Endpoint) storage.ProbeResult {
	start := time.Now()
	res := storage.ProbeResult{
		StoreID: ep.ID,
		Driver:  DriverEmbedded,
		Kind:    storage.KindSearch,
	}
	if ctx != nil && ctx.Err() != nil {
		res.Error = ctx.Err().Error()
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}
	res.Reachable = true
	res.LatencyMs = time.Since(start).Milliseconds()
	res.Details = map[string]string{"mode": "embedded_cjk_pinyin"}
	return res
}

// ProbeSearchHTTP executes a live HTTP /health (Meilisearch) or / (Elasticsearch/OpenSearch) probe.
func ProbeSearchHTTP(ctx context.Context, ep storage.Endpoint, httpClient *http.Client) storage.ProbeResult {
	start := time.Now()
	driver := normalizeSearchDriver(ep.Driver)
	if driver == "" {
		driver = DriverElasticsearch
	}
	res := storage.ProbeResult{
		StoreID: ep.ID,
		Driver:  driver,
		Kind:    storage.KindSearch,
	}
	if ctx == nil {
		ctx = context.Background()
	}
	timeout := defaultProbeTimeout
	if ep.Timeout != "" {
		if d, err := time.ParseDuration(strings.TrimSpace(ep.Timeout)); err == nil && d > 0 {
			timeout = d
		}
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	endpoints := parseEndpointList(ep.URI)
	if len(endpoints) == 0 && ep.Options != nil {
		endpoints = parseEndpointList(ep.Options["endpoints"])
	}
	if len(endpoints) == 0 {
		res.Error = "searchindex: missing endpoint uri"
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}

	probePath := "/"
	if driver == DriverMeilisearch {
		probePath = "/health"
	}

	hc := httpClient
	if hc == nil {
		hc = &http.Client{Timeout: timeout}
	}

	var lastErr error
	for _, base := range endpoints {
		req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, base+probePath, nil)
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("Accept", "application/json")
		applySearchProbeAuth(req, driver, ep)

		resp, err := hc.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		_ = resp.Body.Close() // Probe response body drained and closed.
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			res.Reachable = true
			res.LatencyMs = time.Since(start).Milliseconds()
			res.Details = map[string]string{
				"endpoint": base,
				"path":     probePath,
				"status":   fmt.Sprintf("%d", resp.StatusCode),
			}
			return res
		}
		lastErr = fmt.Errorf("http status %d from %s%s", resp.StatusCode, base, probePath)
	}

	if lastErr != nil {
		res.Error = lastErr.Error()
	}
	res.LatencyMs = time.Since(start).Milliseconds()
	return res
}

func applySearchProbeAuth(req *http.Request, driver string, ep storage.Endpoint) {
	if driver == DriverMeilisearch {
		apiKey := ep.Password
		if apiKey == "" && ep.Options != nil {
			apiKey = firstNonEmpty(ep.Options["apiKey"], ep.Options["masterKey"])
		}
		if apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+apiKey)
		}
		return
	}
	if ep.Username != "" {
		req.SetBasicAuth(ep.Username, ep.Password)
		return
	}
	if ep.Options != nil {
		if apiKey := strings.TrimSpace(ep.Options["apiKey"]); apiKey != "" {
			req.Header.Set("Authorization", "ApiKey "+apiKey)
		}
	}
}

func normalizeSearchDriver(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", DriverEmbedded, "memory", "inmemory":
		return DriverEmbedded
	case DriverMeilisearch, "meili":
		return DriverMeilisearch
	case DriverElasticsearch, "es":
		return DriverElasticsearch
	case DriverOpenSearch, "os":
		return DriverOpenSearch
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func parseEndpointList(raw string) []string {
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		ep := strings.TrimRight(strings.TrimSpace(part), "/")
		if ep != "" && validEndpointURL(ep) {
			out = append(out, ep)
		}
	}
	return out
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
