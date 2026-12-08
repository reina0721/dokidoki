package index

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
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

type videoGen struct {
	gen           uint64
	storeID       string
	driver        string
	fingerprint   string
	reader        api.CandidateReader
	writer        api.ProjectionWriter
	stopDiscovery func(context.Context) error

	refs      atomic.Int64
	draining  atomic.Bool
	doneCh    chan struct{}
	doneOnce  sync.Once
	closeOnce sync.Once
	closeErr  error
}

func newVideoGen(gen uint64, storeID, driver, fp string, reader api.CandidateReader, writer api.ProjectionWriter, stopFn func(context.Context) error) *videoGen {
	return &videoGen{
		gen:           gen,
		storeID:       storeID,
		driver:        driver,
		fingerprint:   fp,
		reader:        reader,
		writer:        writer,
		stopDiscovery: stopFn,
		doneCh:        make(chan struct{}),
	}
}

func (g *videoGen) acquire() bool {
	if g == nil || g.draining.Load() {
		return false
	}
	g.refs.Add(1)
	if g.draining.Load() {
		g.release()
		return false
	}
	return true
}

func (g *videoGen) release() {
	if g == nil {
		return
	}
	if g.refs.Add(-1) == 0 && g.draining.Load() {
		g.doneOnce.Do(func() { close(g.doneCh) })
	}
}

func (g *videoGen) startDrain() {
	if g == nil {
		return
	}
	g.draining.Store(true)
	if g.refs.Load() == 0 {
		g.doneOnce.Do(func() { close(g.doneCh) })
	}
}

func (g *videoGen) stop(ctx context.Context) error {
	if g == nil || g.stopDiscovery == nil {
		return nil
	}
	g.closeOnce.Do(func() {
		g.closeErr = g.stopDiscovery(ctx)
	})
	return g.closeErr
}

// Dynamic manages topology-driven hot-swapping for videosearch across embedded,
// Meilisearch, and Elasticsearch/OpenSearch backends.
type Dynamic struct {
	baseCfg    deployment.AccessSettings
	httpClient *http.Client
	gate       dependency.Gate
	topology   storage.Router

	active    atomic.Pointer[videoGen]
	closed    atomic.Bool
	quiescing atomic.Bool

	swapMu     sync.Mutex
	swapCtx    context.Context
	swapCancel context.CancelFunc

	unsubMu sync.Mutex
	unsub   func()

	statusMu sync.RWMutex
	nextGen  uint64
	draining map[uint64]*videoGen

	drainWG  sync.WaitGroup
	stopCh   chan struct{}
	stopOnce sync.Once
}

// NewDynamic builds a hot-swappable video search coordinator without performing network I/O.
func NewDynamic(cfg deployment.AccessSettings, httpClient *http.Client, gate dependency.Gate, topology storage.Router) (*Dynamic, error) {
	swapCtx, swapCancel := context.WithCancel(context.Background())
	d := &Dynamic{
		baseCfg:    cfg,
		httpClient: httpClient,
		gate:       gate,
		topology:   topology,
		swapCtx:    swapCtx,
		swapCancel: swapCancel,
		draining:   make(map[uint64]*videoGen),
		stopCh:     make(chan struct{}),
	}

	initGen, err := d.buildFallbackGen(1)
	if err != nil {
		swapCancel()
		return nil, err
	}
	d.nextGen = 1
	d.active.Store(initGen)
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

// Open reconciles the current RoleSearch topology binding and subscribes to live updates
// (preferring pre-publication SubscribePrepare).
func (d *Dynamic) Open(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if d.closed.Load() || d.quiescing.Load() {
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

	if ep, ok := top.ResolveRole(storage.RoleSearch); ok {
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
	if d.closed.Load() || d.quiescing.Load() {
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
	d.quiescing.Store(true)
	d.unsubscribe()
	d.swapCancel()

	d.swapMu.Lock()
	d.closed.Store(true)
	gens := d.snapshotGenerationsLocked()
	d.swapMu.Unlock()

	for _, g := range gens {
		g.startDrain()
	}
	var errs []error
	for _, g := range gens {
		if err := g.stop(ctx); err != nil {
			errs = append(errs, err)
		}
		select {
		case <-g.doneCh:
		case <-ctx.Done():
			errs = append(errs, ctx.Err())
		}
	}
	if err := d.waitDrainWorkers(ctx); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// Close ensures quiescence and releases all generation resources.
func (d *Dynamic) Close(ctx context.Context) error {
	err := d.Quiesce(ctx)
	d.stopOnce.Do(func() { close(d.stopCh) })
	_ = d.waitDrainWorkers(ctx) // Drain workers exit on stopCh during shutdown.
	return err
}

func (d *Dynamic) prepareTopology(ctx context.Context, top storage.Topology) (storage.PreparedTopology, error) {
	if d.quiescing.Load() || d.closed.Load() {
		return storage.PreparedTopology{}, errors.New("video search is closed")
	}
	ep, ok := top.ResolveRole(storage.RoleSearch)
	var (
		nextGen *videoGen
		err     error
	)
	if !ok {
		nextGen, err = d.buildFallbackGen(0)
	} else {
		nextGen, err = d.buildEndpointGen(ctx, 0, ep)
	}
	if err != nil {
		return storage.PreparedTopology{}, err
	}
	if cur := d.active.Load(); cur != nil && cur.fingerprint == nextGen.fingerprint {
		_ = nextGen.stop(context.Background()) // Candidate matches active generation; stop unused discovery loop.
		return storage.PreparedTopology{}, nil
	}

	var committed atomic.Bool
	return storage.PreparedTopology{
		Commit: func() {
			d.swapMu.Lock()
			defer d.swapMu.Unlock()
			if d.quiescing.Load() || d.closed.Load() {
				return
			}
			d.statusMu.Lock()
			d.nextGen++
			nextGen.gen = d.nextGen
			d.statusMu.Unlock()

			prev := d.active.Swap(nextGen)
			committed.Store(true)
			if prev != nil {
				d.scheduleDrain(prev)
			}
		},
		Release: func() {
			if !committed.Load() {
				_ = nextGen.stop(context.Background()) // Aborted candidate topology; stop unused discovery loop.
			}
		},
	}, nil
}

func (d *Dynamic) onTopologyChanged(top storage.Topology) {
	if d.quiescing.Load() || d.closed.Load() {
		return
	}
	ctx, cancel := context.WithTimeout(d.swapCtx, defaultSwapTimeout)
	defer cancel()
	ep, ok := top.ResolveRole(storage.RoleSearch)
	_ = d.applyTarget(ctx, ep, ok) // Preserve active generation when a dynamic swap probe fails.
}

func (d *Dynamic) applyTarget(ctx context.Context, ep storage.Endpoint, fromTopology bool) error {
	d.swapMu.Lock()
	defer d.swapMu.Unlock()
	if d.quiescing.Load() || d.closed.Load() {
		return errors.New("video search is closed")
	}

	d.statusMu.RLock()
	nextID := d.nextGen + 1
	d.statusMu.RUnlock()

	var (
		nextGen *videoGen
		err     error
	)
	if !fromTopology {
		nextGen, err = d.buildFallbackGen(nextID)
	} else {
		nextGen, err = d.buildEndpointGen(ctx, nextID, ep)
	}
	if err != nil {
		return err
	}
	if cur := d.active.Load(); cur != nil && cur.fingerprint == nextGen.fingerprint {
		return nil
	}

	d.statusMu.Lock()
	d.nextGen = nextID
	d.statusMu.Unlock()

	prev := d.active.Swap(nextGen)
	if prev != nil {
		d.scheduleDrain(prev)
	}
	return nil
}

func (d *Dynamic) buildFallbackGen(genID uint64) (*videoGen, error) {
	if hasExplicitStaticConfig(d.baseCfg) {
		r, err := Bind(d.baseCfg.Read, d.httpClient, d.gate)
		if err != nil {
			return nil, err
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
		return newVideoGen(genID, "env-elasticsearch", driverElasticsearch, fp, r.CandidateReader(), w.ProjectionWriter(), r.StopDiscovery), nil
	}

	emb := NewEmbeddedVideoIndex()
	fp := "embedded-default\x00" + driverEmbedded
	return newVideoGen(genID, "embedded-default", driverEmbedded, fp, emb.CandidateReader(), emb.ProjectionWriter(), nil), nil
}

func (d *Dynamic) buildEndpointGen(ctx context.Context, genID uint64, ep storage.Endpoint) (*videoGen, error) {
	driver := normalizeDriver(ep.Driver)
	storeID := strings.TrimSpace(ep.ID)
	if storeID == "" {
		storeID = driver
	}
	indexName := firstNonEmpty(ep.Database, ep.Options["videoIndex"], ep.Options["index"], d.baseCfg.Read.Index)

	switch driver {
	case driverEmbedded:
		emb := NewEmbeddedVideoIndex()
		fp := strings.Join([]string{storeID, driverEmbedded, indexName}, "\x00")
		return newVideoGen(genID, storeID, driverEmbedded, fp, emb.CandidateReader(), emb.ProjectionWriter(), nil), nil

	case driverMeilisearch:
		endpoints := parseHTTPURIs(ep.URI)
		if len(endpoints) == 0 && ep.Options != nil {
			endpoints = parseHTTPURIs(ep.Options["endpoints"])
		}
		if len(endpoints) == 0 {
			return nil, errors.New("videosearch: meilisearch endpoint requires valid HTTP(S) URI")
		}
		apiKey := firstNonEmpty(ep.Password, ep.Options["apiKey"], ep.Options["masterKey"])
		hc := d.effectiveHTTPClient()
		if err := probeRemoteSearch(ctx, hc, endpoints, "/health", "", apiKey, true); err != nil {
			return nil, err
		}
		ms := NewMeiliVideoIndex(endpoints, indexName, apiKey, hc, d.gate)
		fp := strings.Join([]string{storeID, driverMeilisearch, strings.Join(endpoints, ","), indexName, apiKey}, "\x00")
		return newVideoGen(genID, storeID, driverMeilisearch, fp, ms.CandidateReader(), ms.ProjectionWriter(), nil), nil

	case driverElasticsearch, driverOpenSearch:
		endpoints := parseHTTPURIs(ep.URI)
		if len(endpoints) == 0 && ep.Options != nil {
			endpoints = parseHTTPURIs(ep.Options["endpoints"])
		}
		if len(endpoints) == 0 {
			return nil, fmt.Errorf("videosearch: %s endpoint requires valid HTTP(S) URI", driver)
		}
		hc := d.effectiveHTTPClient()
		if err := probeRemoteSearch(ctx, hc, endpoints, "/", strings.TrimSpace(ep.Username), ep.Password, false); err != nil {
			return nil, err
		}
		esClient := transport.NewOptionalAuth(strings.Join(endpoints, ","), strings.TrimSpace(ep.Username), ep.Password, hc.Transport)
		if esClient == nil {
			return nil, fmt.Errorf("videosearch: failed to construct %s transport", driver)
		}
		idx := NewGated(indexName, esClient, d.gate)
		fp := strings.Join([]string{storeID, driver, strings.Join(endpoints, ","), indexName, ep.Username, ep.Password}, "\x00")
		return newVideoGen(genID, storeID, driver, fp, idx.CandidateReader(), idx.ProjectionWriter(), idx.StopDiscovery), nil

	default:
		return nil, fmt.Errorf("videosearch: unsupported search driver %q", ep.Driver)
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
		_ = resp.Body.Close() // Drain and close probe response body.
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

func (d *Dynamic) effectiveHTTPClient() *http.Client {
	if d.httpClient != nil {
		return d.httpClient
	}
	return &http.Client{Timeout: defaultSwapTimeout}
}

func (d *Dynamic) scheduleDrain(old *videoGen) {
	old.startDrain()
	if old.refs.Load() == 0 {
		stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = old.stop(stopCtx) // Drained generation has no active callers; release discovery immediately.
		cancel()
		return
	}
	d.statusMu.Lock()
	d.draining[old.gen] = old
	d.statusMu.Unlock()

	d.drainWG.Add(1)
	go func() {
		defer d.drainWG.Done()
		timer := time.NewTimer(defaultDrainTimeout)
		defer timer.Stop()
		select {
		case <-old.doneCh:
		case <-d.stopCh:
		case <-timer.C:
		}
		stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = old.stop(stopCtx) // Drained generation settled or timed out; release discovery.
		cancel()
		d.statusMu.Lock()
		delete(d.draining, old.gen)
		d.statusMu.Unlock()
	}()
}

func (d *Dynamic) snapshotGenerationsLocked() []*videoGen {
	var gens []*videoGen
	if cur := d.active.Load(); cur != nil {
		gens = append(gens, cur)
	}
	d.statusMu.RLock()
	for _, g := range d.draining {
		gens = append(gens, g)
	}
	d.statusMu.RUnlock()
	return gens
}

func (d *Dynamic) waitDrainWorkers(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		d.drainWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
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

func (d *Dynamic) acquire() (*videoGen, error) {
	for {
		if d.closed.Load() {
			return nil, errors.New("video search is closed")
		}
		g := d.active.Load()
		if g == nil {
			return nil, errors.New("video search is unconfigured")
		}
		if g.acquire() {
			return g, nil
		}
		runtime.Gosched()
	}
}

type dynamicCandidateView struct{ d *Dynamic }

func (v dynamicCandidateView) Enabled() bool {
	if v.d.closed.Load() {
		return false
	}
	g := v.d.active.Load()
	return g != nil && g.reader != nil && g.reader.Enabled()
}

func (v dynamicCandidateView) Candidates(ctx context.Context, in api.Query) (api.Candidates, error) {
	g, err := v.d.acquire()
	if err != nil {
		return api.Candidates{}, err
	}
	defer g.release()
	return g.reader.Candidates(ctx, in)
}

type dynamicProjectionView struct{ d *Dynamic }

func (v dynamicProjectionView) Enabled() bool {
	if v.d.closed.Load() {
		return false
	}
	g := v.d.active.Load()
	return g != nil && g.writer != nil && g.writer.Enabled()
}

func (v dynamicProjectionView) Publish(ctx context.Context, p api.Projection) error {
	g, err := v.d.acquire()
	if err != nil {
		return err
	}
	defer g.release()
	return g.writer.Publish(ctx, p)
}

func (v dynamicProjectionView) Delete(ctx context.Context, id int64) error {
	g, err := v.d.acquire()
	if err != nil {
		return err
	}
	defer g.release()
	return g.writer.Delete(ctx, id)
}
