package engine

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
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
	res.Stage = storage.ProbeStageReady
	res.LatencyMs = time.Since(start).Milliseconds()
	res.Details = map[string]string{"mode": "embedded_cjk_pinyin"}
	return res
}

func buildSearchHTTPClient(ep storage.Endpoint, baseClient *http.Client, fallbackTimeout time.Duration) (*http.Client, string, error) {
	timeout := fallbackTimeout
	if strings.TrimSpace(ep.Timeout) != "" {
		d, err := time.ParseDuration(strings.TrimSpace(ep.Timeout))
		if err != nil || d <= 0 {
			return nil, "", fmt.Errorf("searchindex: invalid timeout %q", ep.Timeout)
		}
		timeout = d
	}

	endpoints := parseEndpointList(ep.URI)
	if len(endpoints) == 0 && ep.Options != nil {
		endpoints = parseEndpointList(ep.Options["endpoints"])
	}
	var defaultHost string
	var hasHTTPS bool
	for _, raw := range endpoints {
		if u, err := url.Parse(raw); err == nil {
			if defaultHost == "" {
				defaultHost = u.Host
			}
			if strings.EqualFold(u.Scheme, "https") {
				hasHTTPS = true
			}
		}
	}

	mode := storage.ResolveTLSMode(ep)
	forceTLS := hasHTTPS || mode == storage.TLSModeInsecure || mode == storage.TLSModeVerifyFull
	if mode == storage.TLSModeDisable {
		forceTLS = false
	}
	tlsCfg, _, err := storage.BuildClientTLSConfig(ep, defaultHost, forceTLS)
	if err != nil {
		return nil, "", err
	}
	tlsDigest := string(mode) + "|" + ep.TLSCA + "|" + ep.TLSCert + "|" + strconv.FormatBool(tlsCfg != nil)

	if baseClient != nil && tlsCfg == nil && ep.MaxPoolSize == 0 && strings.TrimSpace(ep.Timeout) == "" {
		return baseClient, tlsDigest, nil
	}

	var baseTr *http.Transport
	if baseClient != nil {
		if tr, ok := baseClient.Transport.(*http.Transport); ok && tr != nil {
			baseTr = tr.Clone()
		}
	}
	if baseTr == nil {
		if dt, ok := http.DefaultTransport.(*http.Transport); ok && dt != nil {
			baseTr = dt.Clone()
		} else {
			baseTr = &http.Transport{}
		}
	}
	if tlsCfg != nil {
		baseTr.TLSClientConfig = tlsCfg
	}
	if ep.MaxPoolSize > 0 {
		poolCap := int(ep.MaxPoolSize)
		baseTr.MaxIdleConnsPerHost = poolCap
		if baseTr.MaxIdleConns < poolCap {
			baseTr.MaxIdleConns = poolCap
		}
	}

	out := &http.Client{
		Transport: baseTr,
		Timeout:   timeout,
	}
	if baseClient != nil && baseClient.Transport != nil {
		if _, isStd := baseClient.Transport.(*http.Transport); !isStd && tlsCfg == nil {
			// Preserve custom test RoundTripper mocks when no custom TLS override was requested.
			out.Transport = baseClient.Transport
		}
	}
	return out, tlsDigest, nil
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
		EffectiveOptions: map[string]string{
			"tlsMode": string(storage.ResolveTLSMode(ep)),
		},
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
		res.Stage = storage.ProbeStageAddress
		res.HintCode = "search_missing_uri"
		res.Hint = "请填写搜索引擎 HTTP/HTTPS 地址（例如 http://meilisearch:7700 或 https://opensearch:9200）。"
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}

	hc, _, err := buildSearchHTTPClient(ep, httpClient, timeout)
	if err != nil {
		res.Error = err.Error()
		res.Stage = storage.ProbeStageTLS
		res.HintCode = "search_invalid_tls"
		res.Hint = "搜索引擎连接参数或 SSL/TLS 证书格式无效，请检查 URI、超时与 PEM 证书。"
		res.LatencyMs = time.Since(start).Milliseconds()
		return res
	}

	probePath := "/"
	if driver == DriverMeilisearch {
		probePath = "/health"
	}

	var (
		lastErr    error
		lastStatus int
	)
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
			res.Stage = storage.ProbeStageReady
			res.LatencyMs = time.Since(start).Milliseconds()
			res.Details = map[string]string{
				"endpoint": base,
				"path":     probePath,
				"status":   fmt.Sprintf("%d", resp.StatusCode),
			}
			return res
		}
		lastStatus = resp.StatusCode
		lastErr = fmt.Errorf("http status %d from %s%s", resp.StatusCode, base, probePath)
	}

	if lastErr != nil {
		res.Error = lastErr.Error()
		if lastStatus == http.StatusUnauthorized || lastStatus == http.StatusForbidden {
			res.Stage = storage.ProbeStageAuth
			res.HintCode = "search_auth_failed"
			if driver == DriverMeilisearch {
				res.Hint = "Meilisearch 鉴权未通过（HTTP " + strconv.Itoa(lastStatus) + "）：请核对 Master Key / API Key。"
			} else {
				res.Hint = "Elasticsearch / OpenSearch 鉴权未通过（HTTP " + strconv.Itoa(lastStatus) + "）：请核对用户名密码或 API Key。"
			}
		} else if lastStatus > 0 {
			res.Stage = storage.ProbeStageTarget
			res.HintCode = "search_unexpected_http_status"
			res.Hint = "搜索引擎返回了非预期的 HTTP 状态码（" + strconv.Itoa(lastStatus) + "），请确认端口与引擎类型（Meilisearch / Elasticsearch / OpenSearch）是否对应。"
		} else {
			res.Stage, res.HintCode, res.Hint = storage.ClassifyProbeTransportError(lastErr)
		}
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
