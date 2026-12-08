package engine

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

const (
	defaultSwapTimeout   = 10 * time.Second
	defaultDrainTimeout  = 15 * time.Second
	defaultEmbedStoreID  = "embedded-default"
	envSearchStoreID     = "env-elasticsearch"
)

var _ search.IndexClient = (*Manager)(nil)

type searchGen struct {
	gen         uint64
	storeID     string
	driver      string
	fingerprint string
	client      search.IndexClient

	refs     atomic.Int64
	draining atomic.Bool
	doneCh   chan struct{}
	doneOnce sync.Once
}

func newSearchGen(gen uint64, storeID, driver, fp string, client search.IndexClient) *searchGen {
	return &searchGen{
		gen:         gen,
		storeID:     storeID,
		driver:      driver,
		fingerprint: fp,
		client:      client,
		doneCh:      make(chan struct{}),
	}
}

func (g *searchGen) acquire() bool {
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

func (g *searchGen) release() {
	if g == nil {
		return
	}
	if g.refs.Add(-1) == 0 && g.draining.Load() {
		g.doneOnce.Do(func() { close(g.doneCh) })
	}
}

func (g *searchGen) startDrain() {
	if g == nil {
		return
	}
	g.draining.Store(true)
	if g.refs.Load() == 0 {
		g.doneOnce.Do(func() { close(g.doneCh) })
	}
}

// Manager provides a hot-swappable search.IndexClient backed by a zero-config
// embedded CJK/Pinyin search engine by default, switching dynamically across
// embedded, Meilisearch, and Elasticsearch/OpenSearch via storage.topology@1.
type Manager struct {
	baseCfg    Settings
	httpClient *http.Client
	gate       dependency.Gate
	topology   storage.Router

	active    atomic.Pointer[searchGen]
	closed    atomic.Bool
	quiescing atomic.Bool

	swapMu     sync.Mutex
	swapCtx    context.Context
	swapCancel context.CancelFunc

	unsubMu sync.Mutex
	unsub   func()

	statusMu      sync.RWMutex
	nextGen       uint64
	draining      map[uint64]*searchGen
	lastSwapError string
	lastSwapAt    int64

	drainWG  sync.WaitGroup
	stopCh   chan struct{}
	stopOnce sync.Once
}

// NewManager constructs a topology-aware search Manager without performing I/O or spawning goroutines.
func NewManager(cfg Settings, httpClient *http.Client, gate dependency.Gate, topology storage.Router) *Manager {
	if cfg.IndexName == "" {
		cfg.IndexName = DefaultIndexName
	}
	if cfg.Analyzer == "" {
		cfg.Analyzer = AnalyzerStandard
	}
	swapCtx, swapCancel := context.WithCancel(context.Background())
	m := &Manager{
		baseCfg:    cfg,
		httpClient: httpClient,
		gate:       gate,
		topology:   topology,
		swapCtx:    swapCtx,
		swapCancel: swapCancel,
		draining:   make(map[uint64]*searchGen),
		stopCh:     make(chan struct{}),
	}

	// Activate initial local/env generation synchronously without network I/O so
	// callers without a host lifecycle still obtain a working zero-config engine.
	var (
		initClient search.IndexClient
		storeID    string
		driver     string
		fp         string
	)
	if len(cfg.Endpoints) > 0 && httpClient != nil {
		initClient = New(cfg, httpClient, gate)
		storeID = envSearchStoreID
		driver = DriverElasticsearch
		fp = searchFingerprint(storeID, driver, cfg.Endpoints, cfg.IndexName, cfg.Username, cfg.Password, cfg.Analyzer)
	} else {
		initClient = NewEmbedded()
		storeID = defaultEmbedStoreID
		driver = DriverEmbedded
		fp = searchFingerprint(storeID, driver, nil, cfg.IndexName, "", "", cfg.Analyzer)
	}
	m.nextGen = 1
	m.active.Store(newSearchGen(1, storeID, driver, fp, initClient))
	return m
}

// Open reconciles the initial RoleSearch binding from storage.topology and subscribes to live updates
// (preferring pre-publication SubscribePrepare).
func (m *Manager) Open(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.closed.Load() || m.quiescing.Load() {
		return ErrDisabled
	}
	if m.topology == nil {
		return nil
	}

	var (
		top   storage.Topology
		unsub func()
	)
	if pr, ok := m.topology.(storage.PreparingRouter); ok {
		t, u, err := pr.SubscribePrepare(m.prepareTopology)
		if err != nil {
			return err
		}
		top = t
		unsub = u
	} else {
		top = m.topology.Snapshot()
	}

	if ep, ok := top.ResolveRole(storage.RoleSearch); ok {
		if err := m.applyTarget(ctx, ep, true, true); err != nil {
			if unsub != nil {
				unsub()
			}
			return err
		}
	}

	if unsub == nil {
		unsub = m.topology.Subscribe(m.onTopologyChanged)
	}
	m.unsubMu.Lock()
	if m.closed.Load() || m.quiescing.Load() {
		m.unsubMu.Unlock()
		unsub()
	} else {
		m.unsub = unsub
		m.unsubMu.Unlock()
	}
	return nil
}

// Quiesce unsubscribes from topology updates, stops admission, and drains in-flight calls.
func (m *Manager) Quiesce(ctx context.Context) error {
	m.quiescing.Store(true)
	m.unsubscribe()
	m.swapCancel()

	m.swapMu.Lock()
	m.closed.Store(true)
	gens := m.snapshotGenerationsLocked()
	m.swapMu.Unlock()

	for _, g := range gens {
		g.startDrain()
	}
	var errs []error
	for _, g := range gens {
		select {
		case <-g.doneCh:
		case <-ctx.Done():
			errs = append(errs, ctx.Err())
		}
	}
	if err := m.waitDrainWorkers(ctx); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// Close ensures quiescence and releases subscription state.
func (m *Manager) Close(ctx context.Context) error {
	err := m.Quiesce(ctx)
	m.stopOnce.Do(func() { close(m.stopCh) })
	_ = m.waitDrainWorkers(ctx) // Drain workers exit on stopCh during shutdown.
	return err
}

// SlotStatuses reports live active generation and draining diagnostics for RoleSearch.
func (m *Manager) SlotStatuses() []storage.SlotStatus {
	cur := m.active.Load()
	m.statusMu.RLock()
	st := storage.SlotStatus{
		Slot:                storage.RoleSearch,
		Scope:               "searchindex",
		DrainingGenerations: len(m.draining),
		LastSwapError:       m.lastSwapError,
		LastSwapAt:          m.lastSwapAt,
	}
	m.statusMu.RUnlock()
	if cur != nil {
		st.StoreID = cur.storeID
		st.Driver = cur.driver
		st.ActiveGeneration = cur.gen
	} else {
		st.Driver = DriverEmbedded
	}
	return []storage.SlotStatus{st}
}

func (m *Manager) prepareTopology(ctx context.Context, top storage.Topology) (storage.PreparedTopology, error) {
	if m.quiescing.Load() || m.closed.Load() {
		return storage.PreparedTopology{}, ErrDisabled
	}
	ep, ok := top.ResolveRole(storage.RoleSearch)
	nextClient, storeID, driver, fp, err := m.buildTarget(ctx, ep, ok, ok)
	if err != nil {
		m.recordSwapError(err)
		return storage.PreparedTopology{}, err
	}
	if cur := m.active.Load(); cur != nil && cur.fingerprint == fp {
		return storage.PreparedTopology{}, nil
	}

	return storage.PreparedTopology{
		Commit: func() {
			m.swapMu.Lock()
			defer m.swapMu.Unlock()
			if m.quiescing.Load() || m.closed.Load() {
				return
			}
			m.statusMu.Lock()
			m.nextGen++
			genID := m.nextGen
			m.lastSwapError = ""
			m.lastSwapAt = time.Now().UnixMilli()
			m.statusMu.Unlock()

			next := newSearchGen(genID, storeID, driver, fp, nextClient)
			prev := m.active.Swap(next)
			if prev != nil {
				m.scheduleDrain(prev)
			}
		},
	}, nil
}

func (m *Manager) onTopologyChanged(top storage.Topology) {
	if m.quiescing.Load() || m.closed.Load() {
		return
	}
	ctx, cancel := context.WithTimeout(m.swapCtx, defaultSwapTimeout)
	defer cancel()
	ep, ok := top.ResolveRole(storage.RoleSearch)
	_ = m.applyTarget(ctx, ep, ok, ok) // Swap errors are recorded in SlotStatus while keeping active generation live.
}

func (m *Manager) applyTarget(ctx context.Context, ep storage.Endpoint, fromTopology bool, verifyRemote bool) error {
	m.swapMu.Lock()
	defer m.swapMu.Unlock()
	if m.quiescing.Load() || m.closed.Load() {
		return ErrDisabled
	}

	nextClient, storeID, driver, fp, err := m.buildTarget(ctx, ep, fromTopology, verifyRemote)
	if err != nil {
		m.recordSwapError(err)
		return err
	}
	if cur := m.active.Load(); cur != nil && cur.fingerprint == fp {
		return nil
	}

	m.statusMu.Lock()
	m.nextGen++
	genID := m.nextGen
	m.lastSwapError = ""
	m.lastSwapAt = time.Now().UnixMilli()
	m.statusMu.Unlock()

	next := newSearchGen(genID, storeID, driver, fp, nextClient)
	prev := m.active.Swap(next)
	if prev != nil {
		m.scheduleDrain(prev)
	}
	return nil
}

func (m *Manager) buildTarget(ctx context.Context, ep storage.Endpoint, fromTopology bool, verifyRemote bool) (search.IndexClient, string, string, string, error) {
	if !fromTopology {
		if len(m.baseCfg.Endpoints) > 0 && m.httpClient != nil {
			fp := searchFingerprint(envSearchStoreID, DriverElasticsearch, m.baseCfg.Endpoints, m.baseCfg.IndexName, m.baseCfg.Username, m.baseCfg.Password, m.baseCfg.Analyzer)
			return New(m.baseCfg, m.httpClient, m.gate), envSearchStoreID, DriverElasticsearch, fp, nil
		}
		fp := searchFingerprint(defaultEmbedStoreID, DriverEmbedded, nil, m.baseCfg.IndexName, "", "", m.baseCfg.Analyzer)
		return NewEmbedded(), defaultEmbedStoreID, DriverEmbedded, fp, nil
	}

	driver := normalizeSearchDriver(ep.Driver)
	storeID := strings.TrimSpace(ep.ID)
	if storeID == "" {
		storeID = driver
	}
	indexName := firstNonEmpty(ep.Database, ep.Options["index"], ep.Options["indexName"], m.baseCfg.IndexName, DefaultIndexName)
	analyzer := firstNonEmpty(ep.Options["analyzer"], m.baseCfg.Analyzer, AnalyzerStandard)

	switch driver {
	case DriverEmbedded:
		fp := searchFingerprint(storeID, DriverEmbedded, nil, indexName, "", "", analyzer)
		return NewEmbedded(), storeID, DriverEmbedded, fp, nil

	case DriverMeilisearch:
		endpoints := parseEndpointList(ep.URI)
		if len(endpoints) == 0 && ep.Options != nil {
			endpoints = parseEndpointList(ep.Options["endpoints"])
		}
		if len(endpoints) == 0 {
			return nil, "", "", "", errors.New("searchindex: meilisearch endpoint requires valid HTTP(S) URI")
		}
		apiKey := firstNonEmpty(ep.Password, ep.Options["apiKey"], ep.Options["masterKey"])
		hc := m.effectiveHTTPClient()
		if verifyRemote {
			probeRes := ProbeSearchHTTP(ctx, ep, hc)
			if !probeRes.Reachable {
				return nil, "", "", "", fmt.Errorf("searchindex: meilisearch probe failed: %s", probeRes.Error)
			}
		}
		fp := searchFingerprint(storeID, DriverMeilisearch, endpoints, indexName, "", apiKey, analyzer)
		return NewMeili(endpoints, indexName, apiKey, hc, m.gate), storeID, DriverMeilisearch, fp, nil

	case DriverElasticsearch, DriverOpenSearch:
		endpoints := parseEndpointList(ep.URI)
		if len(endpoints) == 0 && ep.Options != nil {
			endpoints = parseEndpointList(ep.Options["endpoints"])
		}
		if len(endpoints) == 0 {
			return nil, "", "", "", fmt.Errorf("searchindex: %s endpoint requires valid HTTP(S) URI", driver)
		}
		hc := m.effectiveHTTPClient()
		if verifyRemote {
			probeRes := ProbeSearchHTTP(ctx, ep, hc)
			if !probeRes.Reachable {
				return nil, "", "", "", fmt.Errorf("searchindex: %s probe failed: %s", driver, probeRes.Error)
			}
		}
		cfg := Settings{
			Endpoints: endpoints,
			IndexName: indexName,
			Username:  strings.TrimSpace(ep.Username),
			Password:  ep.Password,
			Analyzer:  analyzer,
		}
		fp := searchFingerprint(storeID, driver, endpoints, indexName, cfg.Username, cfg.Password, analyzer)
		return New(cfg, hc, m.gate), storeID, driver, fp, nil

	default:
		return nil, "", "", "", fmt.Errorf("searchindex: unsupported search driver %q", ep.Driver)
	}
}

func (m *Manager) effectiveHTTPClient() *http.Client {
	if m.httpClient != nil {
		return m.httpClient
	}
	return &http.Client{Timeout: defaultSwapTimeout}
}

func searchFingerprint(storeID, driver string, endpoints []string, indexName, user, pass, analyzer string) string {
	return strings.Join([]string{
		storeID,
		driver,
		strings.Join(endpoints, ","),
		indexName,
		user,
		pass,
		analyzer,
	}, "\x00")
}

func (m *Manager) scheduleDrain(old *searchGen) {
	old.startDrain()
	if old.refs.Load() == 0 {
		return
	}
	m.statusMu.Lock()
	m.draining[old.gen] = old
	m.statusMu.Unlock()

	m.drainWG.Add(1)
	go func() {
		defer m.drainWG.Done()
		timer := time.NewTimer(defaultDrainTimeout)
		defer timer.Stop()
		select {
		case <-old.doneCh:
		case <-m.stopCh:
		case <-timer.C:
		}
		m.statusMu.Lock()
		delete(m.draining, old.gen)
		m.statusMu.Unlock()
	}()
}

func (m *Manager) snapshotGenerationsLocked() []*searchGen {
	var gens []*searchGen
	if cur := m.active.Load(); cur != nil {
		gens = append(gens, cur)
	}
	m.statusMu.RLock()
	for _, g := range m.draining {
		gens = append(gens, g)
	}
	m.statusMu.RUnlock()
	return gens
}

func (m *Manager) waitDrainWorkers(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		m.drainWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *Manager) unsubscribe() {
	m.unsubMu.Lock()
	fn := m.unsub
	m.unsub = nil
	m.unsubMu.Unlock()
	if fn != nil {
		fn()
	}
}

func (m *Manager) recordSwapError(err error) {
	m.statusMu.Lock()
	m.lastSwapError = err.Error()
	m.lastSwapAt = time.Now().UnixMilli()
	m.statusMu.Unlock()
}

func (m *Manager) acquire() (*searchGen, error) {
	for {
		if m.closed.Load() {
			return nil, ErrDisabled
		}
		g := m.active.Load()
		if g == nil {
			return nil, ErrDisabled
		}
		if g.acquire() {
			return g, nil
		}
		runtime.Gosched()
	}
}

func (m *Manager) Enabled() bool {
	if m.closed.Load() {
		return false
	}
	g := m.active.Load()
	return g != nil && g.client != nil && g.client.Enabled()
}

func (m *Manager) EnsureSchema(ctx context.Context, synonyms []string) error {
	g, err := m.acquire()
	if err != nil {
		return err
	}
	defer g.release()
	return g.client.EnsureSchema(ctx, synonyms)
}

func (m *Manager) Upsert(ctx context.Context, doc search.Document) error {
	g, err := m.acquire()
	if err != nil {
		return err
	}
	defer g.release()
	return g.client.Upsert(ctx, doc)
}

func (m *Manager) Delete(ctx context.Context, kind, id string) error {
	g, err := m.acquire()
	if err != nil {
		return err
	}
	defer g.release()
	return g.client.Delete(ctx, kind, id)
}

func (m *Manager) Search(ctx context.Context, q search.Query) (search.SearchResult, error) {
	g, err := m.acquire()
	if err != nil {
		return search.SearchResult{}, err
	}
	defer g.release()
	return g.client.Search(ctx, q)
}

func (m *Manager) Suggest(ctx context.Context, prefix string, limit int) ([]string, error) {
	g, err := m.acquire()
	if err != nil {
		return nil, err
	}
	defer g.release()
	return g.client.Suggest(ctx, prefix, limit)
}
