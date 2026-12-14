package engine

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/pool"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

const (
	defaultSwapTimeout  = 10 * time.Second
	defaultDrainTimeout = 15 * time.Second
	defaultEmbedStoreID = "embedded-default"
	envSearchStoreID    = "env-elasticsearch"
)

var _ search.IndexClient = (*Manager)(nil)

type closeableSearchClient interface {
	Close(context.Context) error
}

type exportableSearchClient interface {
	ExportSnapshot() ([]search.Document, []string)
}

// Manager provides a hot-swappable search.IndexClient backed by contracts/infra/pool.EpochPool,
// running a persistent/bounded embedded CJK/Pinyin search engine by default and switching
// dynamically across embedded, Meilisearch, and Elasticsearch/OpenSearch via storage.topology@1
// with automatic zero-downtime document backfill on engine switches.
type Manager struct {
	baseCfg    Settings
	httpClient *http.Client
	gate       dependency.Gate
	topology   storage.Router

	pool *pool.EpochPool[search.IndexClient]

	domainMu    sync.RWMutex
	domainPools map[string]*pool.EpochPool[search.IndexClient]

	swapMu     sync.Mutex
	swapCtx    context.Context
	swapCancel context.CancelFunc

	unsubMu sync.Mutex
	unsub   func()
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
	epool := pool.New[search.IndexClient](pool.Options{
		Slot:         storage.RoleSearch,
		Scope:        "searchindex",
		DrainTimeout: defaultDrainTimeout,
	})
	m := &Manager{
		baseCfg:    cfg,
		httpClient: httpClient,
		gate:       gate,
		topology:   topology,
		pool:        epool,
		domainPools: make(map[string]*pool.EpochPool[search.IndexClient]),
		swapCtx:     swapCtx,
		swapCancel: swapCancel,
	}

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
		fp = searchFingerprint(storeID, driver, cfg.Endpoints, "", cfg.IndexName, cfg.Username, cfg.Password, cfg.Analyzer, "")
	} else {
		initClient = NewEmbedded()
		storeID = defaultEmbedStoreID
		driver = DriverEmbedded
		fp = searchFingerprint(storeID, driver, nil, "", cfg.IndexName, "", "", cfg.Analyzer, "")
	}
	_, _ = m.pool.Swap(storeID, driver, fp, initClient, closeClientFn(initClient))
	return m
}

func closeClientFn(c search.IndexClient) func(context.Context) error {
	if cl, ok := c.(closeableSearchClient); ok {
		return cl.Close
	}
	return nil
}

// Open reconciles the initial RoleSearch binding from storage.topology and subscribes to live updates.
func (m *Manager) Open(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.pool.Quiescing() {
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
	if err := m.reconcileDomainSearchPools(ctx, top, true); err != nil {
		if unsub != nil {
			unsub()
		}
		return err
	}

	if unsub == nil {
		unsub = m.topology.Subscribe(m.onTopologyChanged)
	}
	m.unsubMu.Lock()
	if m.pool.Quiescing() {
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
	m.unsubscribe()
	m.swapCancel()
	var errs []error
	if err := m.pool.Quiesce(ctx); err != nil {
		errs = append(errs, err)
	}
	m.domainMu.RLock()
	dpools := make([]*pool.EpochPool[search.IndexClient], 0, len(m.domainPools))
	for _, dp := range m.domainPools {
		dpools = append(dpools, dp)
	}
	m.domainMu.RUnlock()
	for _, dp := range dpools {
		if err := dp.Quiesce(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Close ensures quiescence and closes active/draining search clients.
func (m *Manager) Close(ctx context.Context) error {
	m.unsubscribe()
	m.swapCancel()
	var errs []error
	if err := m.pool.Close(ctx); err != nil {
		errs = append(errs, err)
	}
	m.domainMu.Lock()
	dpools := m.domainPools
	m.domainPools = make(map[string]*pool.EpochPool[search.IndexClient])
	m.domainMu.Unlock()
	for _, dp := range dpools {
		if err := dp.Close(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// SlotStatuses reports live active generation and draining diagnostics for RoleSearch and domainSearch bindings.
func (m *Manager) SlotStatuses() []storage.SlotStatus {
	out := []storage.SlotStatus{m.pool.Status(DriverEmbedded)}
	m.domainMu.RLock()
	for _, dp := range m.domainPools {
		out = append(out, dp.Status(DriverEmbedded))
	}
	m.domainMu.RUnlock()
	return out
}

func (m *Manager) prepareTopology(ctx context.Context, top storage.Topology) (storage.PreparedTopology, error) {
	if m.pool.Quiescing() {
		return storage.PreparedTopology{}, ErrDisabled
	}
	ep, ok := top.ResolveRole(storage.RoleSearch)
	nextClient, storeID, driver, fp, err := m.buildTarget(ctx, ep, ok, ok)
	if err != nil {
		m.pool.RecordSwapError(err)
		return storage.PreparedTopology{}, err
	}
	if m.pool.MatchesFingerprint(fp) {
		if fn := closeClientFn(nextClient); fn != nil {
			// Candidate client unused because active fingerprint matches.
			_ = fn(context.Background())
		}
		if err := m.reconcileDomainSearchPools(ctx, top, true); err != nil {
			return storage.PreparedTopology{}, err
		}
		return storage.PreparedTopology{}, nil
	}
	m.seedCandidateFromActive(ctx, nextClient)

	var committed atomic.Bool
	return storage.PreparedTopology{
		Commit: func() {
			m.swapMu.Lock()
			defer m.swapMu.Unlock()
			if m.pool.Quiescing() {
				return
			}
			if _, swapErr := m.pool.Swap(storeID, driver, fp, nextClient, closeClientFn(nextClient)); swapErr == nil {
				committed.Store(true)
			}
			// Domain search pool errors are recorded per domain EpochPool during background apply.
			_ = m.reconcileDomainSearchPools(context.Background(), top, false)
		},
		Release: func() {
			if !committed.Load() {
				if fn := closeClientFn(nextClient); fn != nil {
					// Release uncommitted search candidate on aborted prepare.
					_ = fn(context.Background())
				}
			}
		},
	}, nil
}

func (m *Manager) onTopologyChanged(top storage.Topology) {
	if m.pool.Quiescing() {
		return
	}
	ctx, cancel := context.WithTimeout(m.swapCtx, defaultSwapTimeout)
	defer cancel()
	ep, ok := top.ResolveRole(storage.RoleSearch)
	// Swap errors are already recorded on m.pool via RecordSwapError inside applyTarget.
	_ = m.applyTarget(ctx, ep, ok, ok)
	// Domain search errors are recorded on the corresponding domain EpochPool.
	_ = m.reconcileDomainSearchPools(ctx, top, true)
}

func (m *Manager) applyTarget(ctx context.Context, ep storage.Endpoint, fromTopology bool, verifyRemote bool) error {
	m.swapMu.Lock()
	defer m.swapMu.Unlock()
	if m.pool.Quiescing() {
		return ErrDisabled
	}

	nextClient, storeID, driver, fp, err := m.buildTarget(ctx, ep, fromTopology, verifyRemote)
	if err != nil {
		m.pool.RecordSwapError(err)
		return err
	}
	if m.pool.MatchesFingerprint(fp) {
		if fn := closeClientFn(nextClient); fn != nil {
			// Candidate client unused because active fingerprint matches.
			_ = fn(context.Background())
		}
		return nil
	}
	m.seedCandidateFromActive(ctx, nextClient)
	_, err = m.pool.Swap(storeID, driver, fp, nextClient, closeClientFn(nextClient))
	return err
}

func (m *Manager) reconcileDomainSearchPools(ctx context.Context, top storage.Topology, verifyRemote bool) error {
	desired := top.Bindings.DomainSearch
	m.domainMu.Lock()
	for dom, dp := range m.domainPools {
		if _, keep := desired[dom]; !keep {
			delete(m.domainPools, dom)
			// Close retired domain-specific search pool in background after detaching from routing map.
			_ = dp.Close(context.Background())
		}
	}
	m.domainMu.Unlock()

	for dom, storeID := range desired {
		dom = strings.TrimSpace(dom)
		storeID = strings.TrimSpace(storeID)
		if dom == "" || storeID == "" {
			continue
		}
		ep, ok := top.Stores[storeID]
		if !ok {
			continue
		}
		m.domainMu.Lock()
		dp, exists := m.domainPools[dom]
		if !exists {
			dp = pool.New[search.IndexClient](pool.Options{
				Slot:         "domainSearch." + dom,
				Scope:        "searchindex." + dom,
				DrainTimeout: defaultDrainTimeout,
			})
			m.domainPools[dom] = dp
		}
		m.domainMu.Unlock()

		client, resolvedID, driver, fp, err := m.buildTarget(ctx, ep, true, verifyRemote)
		if err != nil {
			dp.RecordSwapError(err)
			return err
		}
		if dp.MatchesFingerprint(fp) {
			if fn := closeClientFn(client); fn != nil {
				// Unused duplicate domain search candidate closed immediately.
				_ = fn(context.Background())
			}
			continue
		}
		if _, err := dp.Swap(resolvedID, driver, fp, client, closeClientFn(client)); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) seedCandidateFromActive(ctx context.Context, next search.IndexClient) {
	if next == nil {
		return
	}
	cur, _, ok := m.pool.Peek()
	if !ok || cur == nil {
		return
	}
	exp, ok := cur.(exportableSearchClient)
	if !ok {
		return
	}
	docs, syns := exp.ExportSnapshot()
	if len(syns) > 0 {
		// Best-effort schema seed during zero-downtime search engine backfill.
		_ = next.EnsureSchema(ctx, syns)
	}
	for _, doc := range docs {
		if ctx.Err() != nil {
			return
		}
		// Best-effort document backfill into candidate engine before atomic swap.
		_ = next.Upsert(ctx, doc)
	}
}

func (m *Manager) buildTarget(ctx context.Context, ep storage.Endpoint, fromTopology bool, verifyRemote bool) (search.IndexClient, string, string, string, error) {
	if !fromTopology {
		if len(m.baseCfg.Endpoints) > 0 && m.httpClient != nil {
			fp := searchFingerprint(envSearchStoreID, DriverElasticsearch, m.baseCfg.Endpoints, "", m.baseCfg.IndexName, m.baseCfg.Username, m.baseCfg.Password, m.baseCfg.Analyzer, "")
			return New(m.baseCfg, m.httpClient, m.gate), envSearchStoreID, DriverElasticsearch, fp, nil
		}
		fp := searchFingerprint(defaultEmbedStoreID, DriverEmbedded, nil, "", m.baseCfg.IndexName, "", "", m.baseCfg.Analyzer, "")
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
		persistDir := strings.TrimSpace(ep.Path)
		if persistDir != "" {
			persistDir = filepath.Join(persistDir, "federated")
		}
		maxDocs := DefaultMaxEmbeddedDocs
		if ep.Options != nil {
			if rawMax := strings.TrimSpace(ep.Options["max_docs"]); rawMax != "" {
				if parsed, pErr := strconv.Atoi(rawMax); pErr == nil && parsed > 0 {
					maxDocs = parsed
				}
			}
		}
		emb, err := NewEmbeddedWithConfig(persistDir, maxDocs)
		if err != nil {
			return nil, "", "", "", fmt.Errorf("searchindex: open embedded store %q: %w", persistDir, err)
		}
		fp := searchFingerprint(storeID, DriverEmbedded, nil, persistDir, indexName, strconv.Itoa(maxDocs), "", analyzer, "")
		return emb, storeID, DriverEmbedded, fp, nil

	case DriverMeilisearch:
		endpoints := parseEndpointList(ep.URI)
		if len(endpoints) == 0 && ep.Options != nil {
			endpoints = parseEndpointList(ep.Options["endpoints"])
		}
		if len(endpoints) == 0 {
			return nil, "", "", "", errors.New("searchindex: meilisearch endpoint requires valid HTTP(S) URI")
		}
		apiKey := firstNonEmpty(ep.Password, ep.Options["apiKey"], ep.Options["masterKey"])
		hc, tlsDigest, hcErr := buildSearchHTTPClient(ep, m.httpClient, defaultSwapTimeout)
		if hcErr != nil {
			return nil, "", "", "", hcErr
		}
		if verifyRemote {
			probeRes := ProbeSearchHTTP(ctx, ep, hc)
			if !probeRes.Reachable {
				return nil, "", "", "", fmt.Errorf("searchindex: meilisearch probe failed: %s", probeRes.Error)
			}
		}
		fp := searchFingerprint(storeID, DriverMeilisearch, endpoints, "", indexName, "", apiKey, analyzer, tlsDigest)
		return NewMeili(endpoints, indexName, apiKey, hc, m.gate), storeID, DriverMeilisearch, fp, nil

	case DriverElasticsearch, DriverOpenSearch:
		endpoints := parseEndpointList(ep.URI)
		if len(endpoints) == 0 && ep.Options != nil {
			endpoints = parseEndpointList(ep.Options["endpoints"])
		}
		if len(endpoints) == 0 {
			return nil, "", "", "", fmt.Errorf("searchindex: %s endpoint requires valid HTTP(S) URI", driver)
		}
		hc, tlsDigest, hcErr := buildSearchHTTPClient(ep, m.httpClient, defaultSwapTimeout)
		if hcErr != nil {
			return nil, "", "", "", hcErr
		}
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
		fp := searchFingerprint(storeID, driver, endpoints, "", indexName, cfg.Username, cfg.Password, analyzer, tlsDigest)
		return New(cfg, hc, m.gate), storeID, driver, fp, nil

	default:
		return nil, "", "", "", fmt.Errorf("searchindex: unsupported search driver %q", ep.Driver)
	}
}

func searchFingerprint(storeID, driver string, endpoints []string, path, indexName, user, pass, analyzer, tlsDigest string) string {
	return strings.Join([]string{
		storeID,
		driver,
		strings.Join(endpoints, ","),
		path,
		indexName,
		user,
		pass,
		analyzer,
		tlsDigest,
	}, "\x00")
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

func (m *Manager) acquire() (*pool.PinnedLease[search.IndexClient], error) {
	lease, err := m.pool.Acquire()
	if err != nil {
		return nil, ErrDisabled
	}
	return lease, nil
}

func (m *Manager) acquireForKind(kind string) (*pool.PinnedLease[search.IndexClient], error) {
	k := strings.ToLower(strings.TrimSpace(kind))
	if k != "" {
		m.domainMu.RLock()
		if len(m.domainPools) > 0 {
			candidates := []string{k, k + "s"}
			switch k {
			case "video", "videos":
				candidates = append(candidates, "library.videos", "library")
			case "post", "posts":
				candidates = append(candidates, "community.posts", "community")
			case "user", "users", "account", "accounts":
				candidates = append(candidates, "accounts", "identity.accounts")
			}
			for _, cand := range candidates {
				if dp, ok := m.domainPools[cand]; ok && dp != nil {
					m.domainMu.RUnlock()
					if lease, err := dp.Acquire(); err == nil {
						return lease, nil
					}
					return m.acquire()
				}
			}
		}
		m.domainMu.RUnlock()
	}
	return m.acquire()
}

func (m *Manager) Enabled() bool {
	c, _, ok := m.pool.Peek()
	return ok && c != nil && c.Enabled()
}

func (m *Manager) EnsureSchema(ctx context.Context, synonyms []string) error {
	lease, err := m.acquire()
	if err != nil {
		return err
	}
	defer lease.Release()
	if err := lease.Value().EnsureSchema(ctx, synonyms); err != nil {
		return err
	}
	m.domainMu.RLock()
	dpools := make([]*pool.EpochPool[search.IndexClient], 0, len(m.domainPools))
	for _, dp := range m.domainPools {
		dpools = append(dpools, dp)
	}
	m.domainMu.RUnlock()
	for _, dp := range dpools {
		if dlease, dErr := dp.Acquire(); dErr == nil {
			// Apply schema to domain-specific search pool on best-effort basis after primary succeeds.
			_ = dlease.Value().EnsureSchema(ctx, synonyms)
			dlease.Release()
		}
	}
	return nil
}

func (m *Manager) Upsert(ctx context.Context, doc search.Document) error {
	lease, err := m.acquireForKind(doc.Kind)
	if err != nil {
		return err
	}
	defer lease.Release()
	return lease.Value().Upsert(ctx, doc)
}

func (m *Manager) Delete(ctx context.Context, kind, id string) error {
	lease, err := m.acquireForKind(kind)
	if err != nil {
		return err
	}
	defer lease.Release()
	return lease.Value().Delete(ctx, kind, id)
}

func (m *Manager) Search(ctx context.Context, q search.Query) (search.SearchResult, error) {
	if len(q.Kinds) == 1 {
		lease, err := m.acquireForKind(q.Kinds[0])
		if err != nil {
			return search.SearchResult{}, err
		}
		defer lease.Release()
		return lease.Value().Search(ctx, q)
	}
	lease, err := m.acquire()
	if err != nil {
		return search.SearchResult{}, err
	}
	defer lease.Release()
	return lease.Value().Search(ctx, q)
}

func (m *Manager) Suggest(ctx context.Context, prefix string, limit int) ([]string, error) {
	lease, err := m.acquire()
	if err != nil {
		return nil, err
	}
	defer lease.Release()
	return lease.Value().Suggest(ctx, prefix, limit)
}
