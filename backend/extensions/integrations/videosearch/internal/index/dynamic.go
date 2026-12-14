package index

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/pool"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/api"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/deployment"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/internal/transport"
)

const (
	driverEmbedded      = "embedded"
	driverMeilisearch   = "meilisearch"
	driverElasticsearch = "elasticsearch"
	driverOpenSearch    = "opensearch"
	defaultSwapTimeout  = 10 * time.Second
	defaultDrainTimeout = 15 * time.Second
)

type videoPorts struct {
	storeID     string
	driver      string
	fingerprint string
	reader      api.CandidateReader
	writer      api.ProjectionWriter
	exporter    func() []api.Projection
	closeFn     func(context.Context) error
}

// Dynamic manages topology-driven hot-swapping for videosearch across persistent embedded,
// Meilisearch, and Elasticsearch/OpenSearch backends via contracts/infra/pool.EpochPool.
type Dynamic struct {
	baseCfg    deployment.AccessSettings
	httpClient *http.Client
	gate       dependency.Gate
	topology   storage.Router

	pool *pool.EpochPool[videoPorts]

	swapMu     sync.Mutex
	swapCtx    context.Context
	swapCancel context.CancelFunc

	unsubMu sync.Mutex
	unsub   func()
}

// NewDynamic builds a hot-swappable video search coordinator without performing network I/O.
func NewDynamic(cfg deployment.AccessSettings, httpClient *http.Client, gate dependency.Gate, topology storage.Router) (*Dynamic, error) {
	swapCtx, swapCancel := context.WithCancel(context.Background())
	epool := pool.New[videoPorts](pool.Options{
		Slot:         storage.RoleSearch,
		Scope:        "videosearch",
		DrainTimeout: defaultDrainTimeout,
	})
	d := &Dynamic{
		baseCfg:    cfg,
		httpClient: httpClient,
		gate:       gate,
		topology:   topology,
		pool:       epool,
		swapCtx:    swapCtx,
		swapCancel: swapCancel,
	}

	initPorts, err := d.buildFallbackPorts()
	if err != nil {
		swapCancel()
		return nil, err
	}
	if _, err := d.pool.Swap(initPorts.storeID, initPorts.driver, initPorts.fingerprint, initPorts, initPorts.closeFn); err != nil {
		swapCancel()
		return nil, err
	}
	return d, nil
}

// CandidateReader returns the read-only CandidateReader view backed by the active generation.
func (d *Dynamic) CandidateReader() api.CandidateReader {
	return dynamicCandidateView{d: d}
}

// ProjectionWriter returns the write-only ProjectionWriter view backed by the active generation.
func (d *Dynamic) ProjectionWriter() api.ProjectionWriter {
	return dynamicProjectionView{d: d}
}

// SlotStatuses reports live active generation and draining diagnostics for videosearch.
func (d *Dynamic) SlotStatuses() []storage.SlotStatus {
	return []storage.SlotStatus{d.pool.Status(driverEmbedded)}
}

// Open reconciles the current RoleSearch topology binding and subscribes to live updates.
func (d *Dynamic) Open(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if d.pool.Quiescing() {
		return errors.New("video search is closed")
	}
	if d.topology == nil {
		return nil
	}

	var (
		top   storage.Topology
		unsub func()
	)
	if pr, ok := d.topology.(storage.PreparingRouter); ok {
		t, u, err := pr.SubscribePrepare(d.prepareTopology)
		if err != nil {
			return err
		}
		top = t
		unsub = u
	} else {
		top = d.topology.Snapshot()
	}

	if ep, ok := resolveVideoSearchTopology(top); ok {
		if err := d.applyTarget(ctx, ep, true); err != nil {
			if unsub != nil {
				unsub()
			}
			return err
		}
	}
	if unsub == nil {
		unsub = d.topology.Subscribe(d.onTopologyChanged)
	}
	d.unsubMu.Lock()
	if d.pool.Quiescing() {
		d.unsubMu.Unlock()
		unsub()
	} else {
		d.unsub = unsub
		d.unsubMu.Unlock()
	}
	return nil
}

// Quiesce unsubscribes from topology updates, stops discovery, and drains active generations.
func (d *Dynamic) Quiesce(ctx context.Context) error {
	d.unsubscribe()
	d.swapCancel()
	return d.pool.Close(ctx)
}

// Close ensures quiescence and releases all generation resources.
func (d *Dynamic) Close(ctx context.Context) error {
	d.unsubscribe()
	d.swapCancel()
	return d.pool.Close(ctx)
}

func (d *Dynamic) prepareTopology(ctx context.Context, top storage.Topology) (storage.PreparedTopology, error) {
	if d.pool.Quiescing() {
		return storage.PreparedTopology{}, errors.New("video search is closed")
	}
	ep, ok := resolveVideoSearchTopology(top)
	var (
		nextPorts videoPorts
		err       error
	)
	if !ok {
		nextPorts, err = d.buildFallbackPorts()
	} else {
		nextPorts, err = d.buildEndpointPorts(ctx, ep)
	}
	if err != nil {
		d.pool.RecordSwapError(err)
		return storage.PreparedTopology{}, err
	}
	if d.pool.MatchesFingerprint(nextPorts.fingerprint) {
		if nextPorts.closeFn != nil {
			_ = nextPorts.closeFn(context.Background())
		}
		return storage.PreparedTopology{}, nil
	}
	d.seedCandidateFromActive(ctx, nextPorts.writer)

	var committed atomic.Bool
	return storage.PreparedTopology{
		Commit: func() {
			d.swapMu.Lock()
			defer d.swapMu.Unlock()
			if d.pool.Quiescing() {
				return
			}
			if _, swapErr := d.pool.Swap(nextPorts.storeID, nextPorts.driver, nextPorts.fingerprint, nextPorts, nextPorts.closeFn); swapErr == nil {
				committed.Store(true)
			}
		},
		Release: func() {
			if !committed.Load() && nextPorts.closeFn != nil {
				_ = nextPorts.closeFn(context.Background())
			}
		},
	}, nil
}

func (d *Dynamic) onTopologyChanged(top storage.Topology) {
	if d.pool.Quiescing() {
		return
	}
	ctx, cancel := context.WithTimeout(d.swapCtx, defaultSwapTimeout)
	defer cancel()
	ep, ok := resolveVideoSearchTopology(top)
	_ = d.applyTarget(ctx, ep, ok)
}

func (d *Dynamic) applyTarget(ctx context.Context, ep storage.Endpoint, fromTopology bool) error {
	d.swapMu.Lock()
	defer d.swapMu.Unlock()
	if d.pool.Quiescing() {
		return errors.New("video search is closed")
	}

	var (
		nextPorts videoPorts
		err       error
	)
	if !fromTopology {
		nextPorts, err = d.buildFallbackPorts()
	} else {
		nextPorts, err = d.buildEndpointPorts(ctx, ep)
	}
	if err != nil {
		d.pool.RecordSwapError(err)
		return err
	}
	if d.pool.MatchesFingerprint(nextPorts.fingerprint) {
		if nextPorts.closeFn != nil {
			_ = nextPorts.closeFn(context.Background())
		}
		return nil
	}
	d.seedCandidateFromActive(ctx, nextPorts.writer)
	_, err = d.pool.Swap(nextPorts.storeID, nextPorts.driver, nextPorts.fingerprint, nextPorts, nextPorts.closeFn)
	return err
}

func (d *Dynamic) seedCandidateFromActive(ctx context.Context, nextWriter api.ProjectionWriter) {
	if nextWriter == nil {
		return
	}
	cur, _, ok := d.pool.Peek()
	if !ok || cur.exporter == nil {
		return
	}
	for _, proj := range cur.exporter() {
		if ctx.Err() != nil {
			return
		}
		_ = nextWriter.Publish(ctx, proj)
	}
}

func (d *Dynamic) buildFallbackPorts() (videoPorts, error) {
	if hasExplicitStaticConfig(d.baseCfg) {
		r, err := Bind(d.baseCfg.Read, d.httpClient, d.gate)
		if err != nil {
			return videoPorts{}, err
		}
		w := r
		if d.baseCfg.Split {
			s := d.baseCfg.Write
			var rt http.RoundTripper
			if d.httpClient != nil {
				rt = d.httpClient.Transport
			}
			w = r.WithWriteTransport(transport.New(s.Hosts, s.User, s.Password, rt))
		}
		fp := strings.Join([]string{"env", driverElasticsearch, d.baseCfg.Read.Hosts, d.baseCfg.Read.Index, d.baseCfg.Read.User}, "\x00")
		return videoPorts{
			storeID:     "env-elasticsearch",
			driver:      driverElasticsearch,
			fingerprint: fp,
			reader:      r.CandidateReader(),
			writer:      w.ProjectionWriter(),
			closeFn:     r.StopDiscovery,
		}, nil
	}

	emb := NewEmbeddedVideoIndex()
	return videoPorts{
		storeID:     "embedded-default",
		driver:      driverEmbedded,
		fingerprint: "embedded-default\x00" + driverEmbedded,
		reader:      emb.CandidateReader(),
		writer:      emb.ProjectionWriter(),
		exporter:    emb.ExportProjections,
		closeFn:     emb.Close,
	}, nil
}

func (d *Dynamic) buildEndpointPorts(ctx context.Context, ep storage.Endpoint) (videoPorts, error) {
	driver := normalizeDriver(ep.Driver)
	storeID := strings.TrimSpace(ep.ID)
	if storeID == "" {
		storeID = driver
	}
	indexName := firstNonEmpty(ep.Database, ep.Options["videoIndex"], ep.Options["index"], d.baseCfg.Read.Index)

	switch driver {
	case driverEmbedded:
		persistDir := strings.TrimSpace(ep.Path)
		if persistDir != "" {
			persistDir = filepath.Join(persistDir, "video")
		}
		maxDocs := DefaultMaxVideoDocs
		if ep.Options != nil {
			if rawMax := strings.TrimSpace(ep.Options["max_docs"]); rawMax != "" {
				if parsed, pErr := strconv.Atoi(rawMax); pErr == nil && parsed > 0 {
					maxDocs = parsed
				}
			}
		}
		emb, err := NewEmbeddedVideoIndexWithConfig(persistDir, maxDocs)
		if err != nil {
			return videoPorts{}, fmt.Errorf("videosearch: open embedded store %q: %w", persistDir, err)
		}
		fp := strings.Join([]string{storeID, driverEmbedded, persistDir, indexName, strconv.Itoa(maxDocs)}, "\x00")
		return videoPorts{
			storeID:     storeID,
			driver:      driverEmbedded,
			fingerprint: fp,
			reader:      emb.CandidateReader(),
			writer:      emb.ProjectionWriter(),
			exporter:    emb.ExportProjections,
			closeFn:     emb.Close,
		}, nil

	case driverMeilisearch:
		endpoints := parseHTTPURIs(ep.URI)
		if len(endpoints) == 0 && ep.Options != nil {
			endpoints = parseHTTPURIs(ep.Options["endpoints"])
		}
		if len(endpoints) == 0 {
			return videoPorts{}, errors.New("videosearch: meilisearch endpoint requires valid HTTP(S) URI")
		}
		apiKey := firstNonEmpty(ep.Password, ep.Options["apiKey"], ep.Options["masterKey"])
		hc, tlsDigest, hcErr := d.buildEndpointHTTPClient(ep)
		if hcErr != nil {
			return videoPorts{}, hcErr
		}
		if err := probeRemoteSearch(ctx, hc, endpoints, "/health", "", apiKey, true); err != nil {
			return videoPorts{}, err
		}
		ms := NewMeiliVideoIndex(endpoints, indexName, apiKey, hc, d.gate)
		fp := strings.Join([]string{storeID, driverMeilisearch, strings.Join(endpoints, ","), indexName, apiKey, tlsDigest}, "\x00")
		return videoPorts{
			storeID:     storeID,
			driver:      driverMeilisearch,
			fingerprint: fp,
			reader:      ms.CandidateReader(),
			writer:      ms.ProjectionWriter(),
		}, nil

	case driverElasticsearch, driverOpenSearch:
		endpoints := parseHTTPURIs(ep.URI)
		if len(endpoints) == 0 && ep.Options != nil {
			endpoints = parseHTTPURIs(ep.Options["endpoints"])
		}
		if len(endpoints) == 0 {
			return videoPorts{}, fmt.Errorf("videosearch: %s endpoint requires valid HTTP(S) URI", driver)
		}
		hc, tlsDigest, hcErr := d.buildEndpointHTTPClient(ep)
		if hcErr != nil {
			return videoPorts{}, hcErr
		}
		if err := probeRemoteSearch(ctx, hc, endpoints, "/", strings.TrimSpace(ep.Username), ep.Password, false); err != nil {
			return videoPorts{}, err
		}
		esClient := transport.NewOptionalAuth(strings.Join(endpoints, ","), strings.TrimSpace(ep.Username), ep.Password, hc.Transport)
		if esClient == nil {
			return videoPorts{}, fmt.Errorf("videosearch: failed to construct %s transport", driver)
		}
		idx := NewGated(indexName, esClient, d.gate)
		fp := strings.Join([]string{storeID, driver, strings.Join(endpoints, ","), indexName, ep.Username, ep.Password, tlsDigest}, "\x00")
		return videoPorts{
			storeID:     storeID,
			driver:      driver,
			fingerprint: fp,
			reader:      idx.CandidateReader(),
			writer:      idx.ProjectionWriter(),
			closeFn:     idx.StopDiscovery,
		}, nil

	default:
		return videoPorts{}, fmt.Errorf("videosearch: unsupported search driver %q", ep.Driver)
	}
}

func hasExplicitStaticConfig(cfg deployment.AccessSettings) bool {
	return cfg.Split ||
		strings.TrimSpace(cfg.Read.Hosts) != "" ||
		strings.TrimSpace(cfg.Read.User) != "" ||
		strings.TrimSpace(cfg.Read.Password) != ""
}

// HasExplicitStaticConfig reports whether deployment env settings explicitly configured remote ES access.
func HasExplicitStaticConfig(cfg deployment.AccessSettings) bool {
	return hasExplicitStaticConfig(cfg)
}

func normalizeDriver(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", driverEmbedded, "memory", "inmemory":
		return driverEmbedded
	case driverMeilisearch, "meili":
		return driverMeilisearch
	case driverElasticsearch, "es":
		return driverElasticsearch
	case driverOpenSearch, "os":
		return driverOpenSearch
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func parseHTTPURIs(raw string) []string {
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		s := strings.TrimRight(strings.TrimSpace(part), "/")
		if s == "" {
			continue
		}
		u, err := url.Parse(s)
		if err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil && u.Fragment == "" && u.RawQuery == "" {
			out = append(out, s)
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

func probeRemoteSearch(ctx context.Context, hc *http.Client, endpoints []string, path, user, secret string, bearer bool) error {
	var lastErr error
	for _, base := range endpoints {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("Accept", "application/json")
		if bearer && secret != "" {
			req.Header.Set("Authorization", "Bearer "+secret)
		} else if user != "" {
			req.SetBasicAuth(user, secret)
		}
		resp, err := hc.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		_ = resp.Body.Close() // HTTP probe body was drained; transport recycles connection automatically.
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return nil
		}
		lastErr = fmt.Errorf("videosearch probe HTTP %d from %s%s", resp.StatusCode, base, path)
	}
	if lastErr == nil {
		lastErr = errors.New("videosearch probe failed")
	}
	return lastErr
}

func resolveVideoSearchTopology(top storage.Topology) (storage.Endpoint, bool) {
	for _, key := range []string{"library.videos", "videos", "video"} {
		if id := strings.TrimSpace(top.Bindings.DomainSearch[key]); id != "" {
			if ep, ok := top.Stores[id]; ok {
				return ep, true
			}
		}
	}
	return top.ResolveRole(storage.RoleSearch)
}

func (d *Dynamic) buildEndpointHTTPClient(ep storage.Endpoint) (*http.Client, string, error) {
	timeout := defaultSwapTimeout
	if strings.TrimSpace(ep.Timeout) != "" {
		parsed, err := time.ParseDuration(strings.TrimSpace(ep.Timeout))
		if err != nil || parsed <= 0 {
			return nil, "", fmt.Errorf("videosearch: invalid timeout %q", ep.Timeout)
		}
		timeout = parsed
	}
	endpoints := parseHTTPURIs(ep.URI)
	if len(endpoints) == 0 && ep.Options != nil {
		endpoints = parseHTTPURIs(ep.Options["endpoints"])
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
	if d.httpClient != nil && tlsCfg == nil && ep.MaxPoolSize == 0 && strings.TrimSpace(ep.Timeout) == "" {
		return d.httpClient, tlsDigest, nil
	}
	var baseTr *http.Transport
	if d.httpClient != nil {
		if tr, ok := d.httpClient.Transport.(*http.Transport); ok && tr != nil {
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
	if d.httpClient != nil && d.httpClient.Transport != nil {
		if _, isStd := d.httpClient.Transport.(*http.Transport); !isStd && tlsCfg == nil {
			out.Transport = d.httpClient.Transport
		}
	}
	return out, tlsDigest, nil
}

func (d *Dynamic) unsubscribe() {
	d.unsubMu.Lock()
	fn := d.unsub
	d.unsub = nil
	d.unsubMu.Unlock()
	if fn != nil {
		fn()
	}
}

func (d *Dynamic) acquire() (*pool.PinnedLease[videoPorts], error) {
	lease, err := d.pool.Acquire()
	if err != nil {
		return nil, errors.New("video search is closed")
	}
	return lease, nil
}

type dynamicCandidateView struct{ d *Dynamic }

func (v dynamicCandidateView) Enabled() bool {
	p, _, ok := v.d.pool.Peek()
	return ok && p.reader != nil && p.reader.Enabled()
}

func (v dynamicCandidateView) Candidates(ctx context.Context, in api.Query) (api.Candidates, error) {
	lease, err := v.d.acquire()
	if err != nil {
		return api.Candidates{}, err
	}
	defer lease.Release()
	return lease.Value().reader.Candidates(ctx, in)
}

type dynamicProjectionView struct{ d *Dynamic }

func (v dynamicProjectionView) Enabled() bool {
	p, _, ok := v.d.pool.Peek()
	return ok && p.writer != nil && p.writer.Enabled()
}

func (v dynamicProjectionView) Publish(ctx context.Context, p api.Projection) error {
	lease, err := v.d.acquire()
	if err != nil {
		return err
	}
	defer lease.Release()
	return lease.Value().writer.Publish(ctx, p)
}

func (v dynamicProjectionView) Delete(ctx context.Context, id int64) error {
	lease, err := v.d.acquire()
	if err != nil {
		return err
	}
	defer lease.Release()
	return lease.Value().writer.Delete(ctx, id)
}
