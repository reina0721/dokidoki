package store

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/pool"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	ctrlcrypto "github.com/reina0721/dokidoki/backend/extensions/system/controlconfig/internal/crypto"
	"github.com/reina0721/dokidoki/backend/extensions/system/controlconfig/internal/schemas"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

const (
	SettingsCacheName   = "controlcfg-settings"
	FlagsCacheName      = "controlcfg-flags"
	WakeupChannel       = "controlcfg:wakeup"
	DefaultCacheTTL     = 10 * time.Second
	DefaultSyncInterval = 5 * time.Second
	DefaultMaxEntries   = 512
)

type cachedNamespace struct {
	found   bool
	version int64
	raw     []byte
}

type cachedFlag struct {
	found bool
	flag  runtimecfg.FeatureFlag
}

type wakeupMessage struct {
	Seq    int64 `json:"seq"`
	Reload bool  `json:"reload,omitempty"`
}

type rawState struct {
	raw     []byte
	version int64
}

type liveRawSnapshot struct {
	current  atomic.Pointer[rawState]
	mu       sync.Mutex
	nextID   uint64
	watchers map[uint64]func(raw []byte, version int64)
	checked  map[uint64]func(context.Context, []byte, int64) error
}

func newLiveRawSnapshot() *liveRawSnapshot {
	s := &liveRawSnapshot{
		watchers: map[uint64]func([]byte, int64){},
		checked:  map[uint64]func(context.Context, []byte, int64) error{},
	}
	s.current.Store(&rawState{})
	return s
}

func (s *liveRawSnapshot) Raw() ([]byte, int64) {
	st := s.current.Load()
	if st == nil {
		return nil, 0
	}
	return slices.Clone(st.raw), st.version
}

func (s *liveRawSnapshot) WatchRaw(fn func(raw []byte, version int64)) func() {
	if fn == nil {
		return func() {}
	}
	s.mu.Lock()
	s.nextID++
	id := s.nextID
	s.watchers[id] = fn
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.watchers, id)
		s.mu.Unlock()
	}
}

func (s *liveRawSnapshot) WatchRawChecked(fn func(context.Context, []byte, int64) error) func() {
	if fn == nil {
		return func() {}
	}
	s.mu.Lock()
	s.nextID++
	id := s.nextID
	s.checked[id] = fn
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.checked, id)
		s.mu.Unlock()
	}
}

func (s *liveRawSnapshot) publish(ctx context.Context, raw []byte, version int64) error {
	// A subscriber can register while another consumer prepares the change.
	// Include those registrations before atomically publishing to ordinary readers.
	var checkedThrough uint64
	s.mu.Lock()
	for checkedThrough < s.nextID {
		checks := make([]func(context.Context, []byte, int64) error, 0, len(s.checked))
		for id, fn := range s.checked {
			if id > checkedThrough {
				checks = append(checks, fn)
			}
		}
		if len(checks) == 0 {
			break
		}
		checkedThrough = s.nextID
		s.mu.Unlock()
		for _, fn := range checks {
			if err := fn(ctx, slices.Clone(raw), version); err != nil {
				return err
			}
		}
		s.mu.Lock()
	}
	s.current.Store(&rawState{raw: slices.Clone(raw), version: version})
	cbs := make([]func([]byte, int64), 0, len(s.watchers))
	for _, fn := range s.watchers {
		cbs = append(cbs, fn)
	}
	s.mu.Unlock()
	for _, fn := range cbs {
		fn(slices.Clone(raw), version)
	}
	return nil
}

// Options configures Service construction.
type Options struct {
	ClusterMode  storageport.ClusterMode
	Endpoint     storageport.Endpoint
	Backend      Backend
	Backends     map[string]runtimecfg.BackendPlugin
	Schemas      *schemas.Collection
	LocalPolicy  configport.LocalKeyPolicy
	Settings     Settings
	HotCache     hotcache.Factory
	Broker       realtime.Broker
	Clock        clock.Source
	Logger       *slog.Logger
	CacheTTL     time.Duration
	SyncInterval time.Duration
}

// Service implements runtimecfg.AdminStore with multi-engine persistence,
// AES-256-GCM sensitive field encryption, local-key lock enforcement,
// lock-free live atomic snapshots, and monotonic change_seq cluster sync.
type Service struct {
	clusterMode   storageport.ClusterMode
	dataDir       string
	masterKeyID   string
	backends      map[string]runtimecfg.BackendPlugin
	writeMu       sync.RWMutex
	backendMu     sync.RWMutex
	endpoint      storageport.Endpoint
	backendPool   *pool.EpochPool[Backend]
	schemas       *schemas.Collection
	localPolicy   configport.LocalKeyPolicy
	boxMu         sync.Mutex
	box           *ctrlcrypto.Box
	settingsCache hotcache.Namespace
	flagsCache    hotcache.Namespace
	broker        realtime.Broker
	clock         clock.Source
	logger        *slog.Logger
	syncInterval  time.Duration

	appliedSeq      atomic.Int64
	scannedSeq      atomic.Int64
	restartRequired atomic.Bool

	snapshots map[string]*liveRawSnapshot // guarded by syncMu

	syncMu          sync.Mutex
	dirtyNamespaces map[string]int64 // namespace -> earliest unapplied journal seq (0 for manual/reload)
	wakeCh          chan struct{}
	pushRebindCh    chan struct{}
	readyOK         atomic.Bool
	fastSyncUntilMs atomic.Int64

	followBeacon     bool
	lastBeaconModNs  int64
	lastBeaconSize   int64
	lastBeaconDigest [32]byte

	endpointWatchMu     sync.Mutex
	nextEndpointWatchID uint64
	endpointWatchers    map[uint64]func(storageport.Endpoint)
}

// OpenBackend instantiates the matching ConfigStore driver from a storage.Endpoint,
// consulting optional pluggable BackendPlugins before built-in SQLite/PostgreSQL engines.
func OpenBackend(ep storageport.Endpoint, plugins map[string]runtimecfg.BackendPlugin) (Backend, error) {
	drv := strings.ToLower(strings.TrimSpace(ep.Driver))
	if plugins != nil {
		if p, ok := plugins[drv]; ok && p.Open != nil {
			return p.Open(ep)
		}
	}
	switch drv {
	case "sqlite":
		return NewSQLiteBackend(ep.Path), nil
	case "postgresql", "postgres", "pg":
		return NewPostgresBackendFromEndpoint(ep), nil
	default:
		return nil, fmt.Errorf("unsupported control store driver %q", ep.Driver)
	}
}

func NewService(opts Options) (*Service, error) {
	clusterMode := opts.ClusterMode
	if clusterMode == "" {
		clusterMode = storageport.ClusterSingleNode
	}
	masterKey := strings.TrimSpace(opts.Settings.MasterKey)
	if clusterMode == storageport.ClusterStatelessHA && masterKey == "" {
		return nil, fmt.Errorf("%w: stateless_ha cluster mode requires an explicit cluster-shared CONFIG_MASTER_KEY", ctrlcrypto.ErrMissingMasterKey)
	}
	backend := opts.Backend
	if backend == nil {
		var err error
		backend, err = OpenBackend(opts.Endpoint, opts.Backends)
		if err != nil {
			return nil, err
		}
	}
	var box *ctrlcrypto.Box
	if masterKey != "" {
		var err error
		box, err = ctrlcrypto.NewBox(opts.Settings.MasterKeyID, masterKey)
		if err != nil {
			return nil, err
		}
	}
	col := opts.Schemas
	if col == nil {
		col = schemas.NewCollection()
	}
	ttl := opts.CacheTTL
	if ttl <= 0 {
		ttl = DefaultCacheTTL
	}
	syncInterval := opts.SyncInterval
	if syncInterval <= 0 {
		syncInterval = opts.Settings.SyncInterval
	}
	if syncInterval <= 0 {
		syncInterval = DefaultSyncInterval
	}
	dataDir := strings.TrimSpace(opts.Settings.DataDir)
	if dataDir == "" {
		dataDir = DefaultDataDir
	}
	bp := pool.New[Backend](pool.Options{Slot: storageport.RoleConfig, Scope: "system.controlconfig"})
	_, _ = bp.Swap(opts.Endpoint.ID, opts.Endpoint.Driver, opts.Endpoint.ID+":"+opts.Endpoint.Driver, backend, func(closeCtx context.Context) error {
		if backend == nil {
			return nil
		}
		return backend.Close(closeCtx)
	})
	svc := &Service{
		clusterMode:     clusterMode,
		dataDir:         dataDir,
		masterKeyID:     strings.TrimSpace(opts.Settings.MasterKeyID),
		backends:        opts.Backends,
		endpoint:        opts.Endpoint.Clone(),
		backendPool:     bp,
		schemas:         col,
		localPolicy:     opts.LocalPolicy,
		box:             box,
		broker:          opts.Broker,
		clock:           opts.Clock,
		logger:          opts.Logger,
		syncInterval:    syncInterval,
		snapshots:        map[string]*liveRawSnapshot{},
		dirtyNamespaces:  map[string]int64{},
		wakeCh:           make(chan struct{}, 1),
		pushRebindCh:     make(chan struct{}, 1),
		followBeacon:     clusterMode == storageport.ClusterSingleNode && opts.Backend == nil && opts.Endpoint.ID != "control_env",
		endpointWatchers: map[uint64]func(storageport.Endpoint){},
	}
	if opts.HotCache != nil {
		nsCache, err := opts.HotCache.Namespace(hotcache.Spec{
			Name:       SettingsCacheName,
			MaxEntries: DefaultMaxEntries,
			DefaultTTL: ttl,
		})
		if err != nil {
			return nil, err
		}
		flagCache, err := opts.HotCache.Namespace(hotcache.Spec{
			Name:       FlagsCacheName,
			MaxEntries: DefaultMaxEntries,
			DefaultTTL: ttl,
		})
		if err != nil {
			return nil, err
		}
		svc.settingsCache = nsCache
		svc.flagsCache = flagCache
	}
	return svc, nil
}

// ensureBox returns the active AES-256-GCM envelope keyring box, lazily loading or generating
// <dataDir>/keyring.json (or migrating <dataDir>/master.key) on single_node deployments.
func (s *Service) ensureBox() (*ctrlcrypto.Box, error) {
	s.boxMu.Lock()
	defer s.boxMu.Unlock()
	if s.box != nil && s.box.Enabled() {
		return s.box, nil
	}
	if s.clusterMode == storageport.ClusterStatelessHA {
		return nil, fmt.Errorf("%w: stateless_ha cluster mode requires an explicit cluster-shared CONFIG_MASTER_KEY", ctrlcrypto.ErrMissingMasterKey)
	}
	box, err := ctrlcrypto.LoadOrGenerateKeyring(s.dataDir, s.masterKeyID)
	if err != nil {
		return nil, err
	}
	s.box = box
	return s.box, nil
}

func (s *Service) activeEndpoint() storageport.Endpoint {
	s.backendMu.RLock()
	ep := s.endpoint
	s.backendMu.RUnlock()
	return ep
}

func (s *Service) acquireBackend() (Backend, func(), error) {
	lease, err := s.backendPool.Acquire()
	if err != nil {
		return nil, func() {}, runtimecfg.ErrUnavailable
	}
	return lease.Value(), lease.Release, nil
}

func schemaHasSensitiveFields(spec runtimecfg.SchemaSpec) bool {
	for _, f := range spec.Fields {
		if f.Sensitive {
			return true
		}
	}
	return false
}

func redactRecordJSON(values map[string]any) []byte {
	if raw, err := json.Marshal(values); err == nil {
		return raw
	}
	return nil
}

// Unit attaches ConfigStore lifecycle, native PushWatcher, broker wakeup, and anti-entropy sync.
func (s *Service) Unit(id string) host.Unit {
	return host.Unit{
		ID: id,
		Init: func(ctx context.Context, res host.ResourceScope, _ host.TaskScope) error {
			if _, err := s.ensureBox(); err != nil {
				return err
			}
			b, rel, err := s.acquireBackend()
			if err != nil {
				return err
			}
			openErr := b.Open(ctx)
			rel()
			if openErr != nil {
				return openErr
			}
			if err := res.Defer("controlconfig-backend", func(closeCtx context.Context) error {
				s.readyOK.Store(false)
				return s.backendPool.Close(closeCtx)
			}); err != nil {
				return errors.Join(err, s.backendPool.Close(ctx))
			}
			s.syncMu.Lock()
			defer s.syncMu.Unlock()
			if _, err := s.checkBeaconRedirectLocked(ctx); err != nil && s.logger != nil {
				s.logger.Warn("bootstrap beacon redirect check failed during init", "error", err)
			}
			b, rel, err = s.acquireBackend()
			if err != nil {
				return err
			}
			if redirRec, hasRedir, rErr := b.GetNamespace(ctx, ControlRedirectNamespace); rErr == nil && hasRedir {
				if targetEP, ok := s.decodeControlRedirectRecord(redirRec); ok && !controlEndpointsEqual(s.activeEndpoint(), targetEP) {
					rel()
					if err := s.followControlEndpointLocked(ctx, targetEP); err != nil {
						return err
					}
					s.readyOK.Store(true)
					return nil
				}
			}
			seq, err := b.LatestChangeSeq(ctx)
			rel()
			if err != nil {
				return err
			}
			if err := s.hydrateAllSnapshots(ctx); err != nil {
				return err
			}
			s.scannedSeq.Store(seq)
			s.appliedSeq.Store(seq)
			s.readyOK.Store(true)
			return nil
		},
		Background: func(ctx context.Context, res host.ResourceScope, tasks host.TaskScope) error {
			if s.broker != nil {
				unsub, err := s.broker.Subscribe(ctx, WakeupChannel, func(_ context.Context, payload []byte) {
					var msg wakeupMessage
					if len(payload) > 0 && json.Unmarshal(payload, &msg) == nil && msg.Reload {
						s.markAllNamespacesDirty()
					}
					s.signalWakeup()
				})
				if err != nil {
					return err
				}
				if err := res.Defer("controlconfig-broker-unsub", func(context.Context) error {
					unsub()
					return nil
				}); err != nil {
					unsub()
					return err
				}
			}
			if err := tasks.Go("controlconfig-push-watcher", false, s.runPushWatchLoop); err != nil {
				return err
			}
			return tasks.Go("controlconfig-sync-loop", false, s.runSyncLoop)
		},
	}
}

func (s *Service) Ping(ctx context.Context) error {
	if !s.readyOK.Load() {
		return runtimecfg.ErrUnavailable
	}
	b, rel, err := s.acquireBackend()
	if err != nil {
		return err
	}
	defer rel()
	return b.Ping(ctx)
}

func (s *Service) signalWakeup() {
	select {
	case s.wakeCh <- struct{}{}:
	default:
	}
}

func (s *Service) signalPushRebind() {
	select {
	case s.pushRebindCh <- struct{}{}:
	default:
	}
	s.signalWakeup()
}

// WatchControlEndpoint registers fn to be notified whenever the active control-plane backend
// endpoint switches (either locally via MigrateBackend or by following a sibling redirect/beacon).
func (s *Service) WatchControlEndpoint(fn func(ep storageport.Endpoint)) func() {
	if s == nil || fn == nil {
		return func() {}
	}
	s.endpointWatchMu.Lock()
	s.nextEndpointWatchID++
	id := s.nextEndpointWatchID
	s.endpointWatchers[id] = fn
	s.endpointWatchMu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			s.endpointWatchMu.Lock()
			delete(s.endpointWatchers, id)
			s.endpointWatchMu.Unlock()
		})
	}
}

func (s *Service) notifyControlEndpointObservers(ep storageport.Endpoint) {
	s.endpointWatchMu.Lock()
	watchers := make([]func(storageport.Endpoint), 0, len(s.endpointWatchers))
	for _, fn := range s.endpointWatchers {
		watchers = append(watchers, fn)
	}
	s.endpointWatchMu.Unlock()
	for _, fn := range watchers {
		fn(ep.Clone())
	}
}

func (s *Service) runPushWatchLoop(runCtx context.Context) error {
	for {
		if runCtx.Err() != nil {
			return nil
		}
		b, rel, err := s.acquireBackend()
		if err != nil {
			select {
			case <-runCtx.Done():
				return nil
			case <-s.pushRebindCh:
				continue
			case <-time.After(100 * time.Millisecond):
				continue
			}
		}
		watcher, ok := b.(PushWatcher)
		if !ok {
			rel()
			select {
			case <-runCtx.Done():
				return nil
			case <-s.pushRebindCh:
				continue
			}
		}
		watchCtx, cancelWatch := context.WithCancel(runCtx)
		doneCh := make(chan struct{})
		go func() {
			defer close(doneCh)
			// WatchPush exit is supervised below via doneCh and runCtx cancellation.
			_ = watcher.WatchPush(watchCtx, func(_ int64) {
				s.signalWakeup()
			})
		}()
		select {
		case <-runCtx.Done():
			cancelWatch()
			<-doneCh
			rel()
			return nil
		case <-s.pushRebindCh:
			cancelWatch()
			<-doneCh
			rel()
		case <-doneCh:
			cancelWatch()
			rel()
			select {
			case <-runCtx.Done():
				return nil
			case <-s.pushRebindCh:
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
}

func (s *Service) effectiveSyncInterval() time.Duration {
	if s.fastSyncUntilMs.Load() > s.nowMillis() {
		return min(s.syncInterval, 50*time.Millisecond)
	}
	return s.syncInterval
}

func (s *Service) runSyncLoop(ctx context.Context) error {
	curInterval := s.effectiveSyncInterval()
	ticker := time.NewTicker(curInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-s.wakeCh:
		case <-ticker.C:
		}
		if _, err := s.SyncNow(ctx); err != nil && ctx.Err() == nil && s.logger != nil {
			s.logger.Warn("control configuration synchronization failed", "appliedSeq", s.appliedSeq.Load(), "error", err)
		}
		if nextInterval := s.effectiveSyncInterval(); nextInterval != curInterval {
			curInterval = nextInterval
			ticker.Reset(curInterval)
		}
	}
}

func (s *Service) hydrateAllSnapshots(ctx context.Context) error {
	if s.settingsCache != nil {
		s.settingsCache.Purge()
	}
	if s.flagsCache != nil {
		s.flagsCache.Purge()
	}
	namespaces := make([]string, 0, len(s.snapshots))
	for ns := range s.snapshots {
		namespaces = append(namespaces, ns)
	}
	slices.Sort(namespaces)
	for _, ns := range namespaces {
		if err := s.refreshNamespaceSnapshot(ctx, ns); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) refreshNamespaceSnapshot(ctx context.Context, namespace string) error {
	if s.settingsCache != nil {
		s.settingsCache.Delete(namespace)
	}
	raw, ver, found, err := s.loadDecryptedRaw(ctx, namespace)
	if err != nil {
		return err
	}
	if found && namespace == "system.migrations" && len(raw) > 0 {
		var migState struct {
			ActiveFenceID string `json:"activeFenceId"`
			FreezeToken   string `json:"freezeToken"`
		}
		if json.Unmarshal(raw, &migState) == nil &&
			(strings.TrimSpace(migState.ActiveFenceID) != "" || strings.TrimSpace(migState.FreezeToken) != "") {
			s.fastSyncUntilMs.Store(s.nowMillis() + 60_000)
		}
	}
	snap := s.snapshots[namespace]
	if snap == nil {
		return nil
	}
	if !found {
		return snap.publish(ctx, nil, 0)
	}
	return snap.publish(ctx, raw, ver)
}

// SyncNow drains all monotonic change_seq events newer than appliedSeq and converges
// local snapshots & caches deterministically across stateless cluster replicas.
func (s *Service) SyncNow(ctx context.Context) (runtimecfg.ClusterStatus, error) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	return s.syncLocked(ctx)
}

func (s *Service) markAllNamespacesDirtyLocked(seq int64) {
	if s.settingsCache != nil {
		s.settingsCache.Purge()
	}
	if s.flagsCache != nil {
		s.flagsCache.Purge()
	}
	for ns := range s.snapshots {
		s.recordDirtyLocked(ns, seq)
	}
}

func (s *Service) markAllNamespacesDirty() {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	s.markAllNamespacesDirtyLocked(0)
}

func (s *Service) recordDirtyLocked(ns string, seq int64) {
	prev, exists := s.dirtyNamespaces[ns]
	if !exists {
		s.dirtyNamespaces[ns] = seq
		return
	}
	if seq > 0 && (prev == 0 || seq < prev) {
		s.dirtyNamespaces[ns] = seq
	}
}

func controlEndpointsEqual(a, b storageport.Endpoint) bool {
	return strings.TrimSpace(a.ID) == strings.TrimSpace(b.ID) &&
		strings.EqualFold(strings.TrimSpace(a.Driver), strings.TrimSpace(b.Driver)) &&
		strings.TrimSpace(a.URI) == strings.TrimSpace(b.URI) &&
		strings.TrimSpace(a.Path) == strings.TrimSpace(b.Path) &&
		strings.TrimSpace(a.Database) == strings.TrimSpace(b.Database) &&
		strings.TrimSpace(a.Username) == strings.TrimSpace(b.Username) &&
		a.Password == b.Password &&
		maps.Equal(a.Options, b.Options)
}

func (s *Service) checkBeaconRedirectLocked(ctx context.Context) (bool, error) {
	if !s.followBeacon || strings.TrimSpace(s.dataDir) == "" {
		return false, nil
	}
	beaconFile := filepath.Join(s.dataDir, "bootstrap.json")
	info, err := os.Stat(beaconFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	modNs := info.ModTime().UnixNano()
	sz := info.Size()
	if modNs == s.lastBeaconModNs && sz == s.lastBeaconSize {
		return false, nil
	}
	raw, err := os.ReadFile(beaconFile)
	if err != nil {
		return false, err
	}
	digest := sha256.Sum256(raw)
	s.lastBeaconModNs = modNs
	s.lastBeaconSize = sz
	if digest == s.lastBeaconDigest {
		return false, nil
	}
	s.lastBeaconDigest = digest

	var beacon storageport.BootstrapBeacon
	if err := json.Unmarshal(raw, &beacon); err != nil {
		return false, err
	}
	targetEP := beacon.ControlEndpoint
	if strings.TrimSpace(targetEP.ID) == "" || strings.TrimSpace(targetEP.Driver) == "" {
		return false, nil
	}
	if controlEndpointsEqual(s.activeEndpoint(), targetEP) {
		return false, nil
	}
	if err := s.followControlEndpointLocked(ctx, targetEP); err != nil {
		// Reset stat watermark so the next sync tick retries if target was momentarily unreachable.
		s.lastBeaconModNs = 0
		s.lastBeaconSize = 0
		s.lastBeaconDigest = [32]byte{}
		return false, err
	}
	return true, nil
}

func (s *Service) followControlEndpointLocked(ctx context.Context, nextEP storageport.Endpoint) error {
	nextBackend, err := OpenBackend(nextEP, s.backends)
	if err != nil {
		return err
	}
	if err := nextBackend.Open(ctx); err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			// Close unactivated candidate control backend when sibling follow fails pre-swap.
			_ = nextBackend.Close(context.Background())
		}
	}()
	if err := nextBackend.Ping(ctx); err != nil {
		return err
	}
	seq, err := nextBackend.LatestChangeSeq(ctx)
	if err != nil {
		return err
	}
	if _, err := s.backendPool.Swap(nextEP.ID, nextEP.Driver, nextEP.ID+":"+nextEP.Driver, nextBackend, func(closeCtx context.Context) error {
		return nextBackend.Close(closeCtx)
	}); err != nil {
		return err
	}
	s.backendMu.Lock()
	s.endpoint = nextEP.Clone()
	s.backendMu.Unlock()
	committed = true
	s.signalPushRebind()
	s.notifyControlEndpointObservers(nextEP.Clone())

	clear(s.dirtyNamespaces)
	s.scannedSeq.Store(seq)
	s.appliedSeq.Store(seq)
	return s.hydrateAllSnapshots(ctx)
}

func (s *Service) syncLocked(ctx context.Context) (runtimecfg.ClusterStatus, error) {
	if swapped, bErr := s.checkBeaconRedirectLocked(ctx); swapped || bErr != nil {
		return s.ClusterStatus(), bErr
	}
	const pageSize = 256
	b, rel, err := s.acquireBackend()
	if err != nil {
		return s.ClusterStatus(), err
	}
	released := false
	releaseOnce := func() {
		if !released {
			released = true
			rel()
		}
	}
	defer releaseOnce()

	var redirectTarget *storageport.Endpoint
	for {
		after := s.scannedSeq.Load()
		events, err := b.ListChangeEventsSince(ctx, after, pageSize)
		if err != nil {
			return s.ClusterStatus(), err
		}
		maxSeq := after
		for _, ev := range events {
			if ev.Seq <= maxSeq {
				return s.ClusterStatus(), fmt.Errorf("%w: non-monotonic configuration journal", runtimecfg.ErrUnavailable)
			}
			if ev.Seq != maxSeq+1 {
				s.markAllNamespacesDirtyLocked(ev.Seq)
			}
			maxSeq = ev.Seq
			if ev.ReloadMode == runtimecfg.ReloadRestartRequired {
				s.restartRequired.Store(true)
			}
			switch ev.Kind {
			case "namespace":
				if ev.TargetKey == ControlRedirectNamespace {
					if redirRec, hasRedir, rErr := b.GetNamespace(ctx, ControlRedirectNamespace); rErr == nil && hasRedir {
						if ep, ok := s.decodeControlRedirectRecord(redirRec); ok && !controlEndpointsEqual(s.activeEndpoint(), ep) {
							cp := ep.Clone()
							redirectTarget = &cp
						}
					}
					continue
				}
				if s.settingsCache != nil {
					s.settingsCache.Delete(ev.TargetKey)
				}
				s.recordDirtyLocked(ev.TargetKey, ev.Seq)
			case "flag":
				if s.flagsCache != nil {
					s.flagsCache.Delete(ev.TargetKey)
				}
			case "reload":
				s.markAllNamespacesDirtyLocked(ev.Seq)
			}
		}
		if maxSeq > after {
			s.scannedSeq.Store(maxSeq)
		}
		if redirectTarget != nil || len(events) < pageSize {
			break
		}
	}

	if redirectTarget != nil {
		releaseOnce()
		err := s.followControlEndpointLocked(ctx, *redirectTarget)
		return s.ClusterStatus(), err
	}

	dirty := make([]string, 0, len(s.dirtyNamespaces))
	for ns := range s.dirtyNamespaces {
		dirty = append(dirty, ns)
	}
	slices.Sort(dirty)

	var errs []error
	for _, ns := range dirty {
		if err := s.refreshNamespaceSnapshot(ctx, ns); err != nil {
			errs = append(errs, fmt.Errorf("refresh namespace %s: %w", ns, err))
			continue
		}
		delete(s.dirtyNamespaces, ns)
	}

	// Update appliedSeq conservatively to the highest sequence up to which EVERY namespace
	// has converged, while scannedSeq guarantees healthy namespaces and flag kill switches
	// are never head-of-line blocked behind a failing namespace watcher.
	scanned := s.scannedSeq.Load()
	if len(s.dirtyNamespaces) == 0 {
		if scanned > s.appliedSeq.Load() {
			s.appliedSeq.Store(scanned)
		}
	} else {
		var minPending int64
		for _, seq := range s.dirtyNamespaces {
			if seq > 0 && (minPending == 0 || seq < minPending) {
				minPending = seq
			}
		}
		if minPending > 1 && minPending-1 > s.appliedSeq.Load() {
			s.appliedSeq.Store(minPending - 1)
		}
	}
	return s.ClusterStatus(), errors.Join(errs...)
}

// A local commit triggers the same ordered replay as a remote wakeup.
func (s *Service) applyCommitted(ctx context.Context, seq int64) error {
	s.notifyCluster(ctx, seq)
	status, err := s.SyncNow(ctx)
	if err == nil && status.AppliedSeq < seq {
		err = runtimecfg.ErrUnavailable
	}
	if err != nil {
		s.signalWakeup()
		return fmt.Errorf("configuration change %d committed but not applied: %w", seq, err)
	}
	return nil
}

func (s *Service) notifyCluster(ctx context.Context, seq int64) {
	s.notifyClusterMessage(ctx, wakeupMessage{Seq: seq})
}

func (s *Service) notifyClusterMessage(ctx context.Context, msg wakeupMessage) {
	if s.broker == nil {
		return
	}
	if payload, err := json.Marshal(msg); err == nil {
		// Best-effort wakeup broadcast; anti-entropy sync loop catches up even if broker drops.
		_ = s.broker.Publish(ctx, WakeupChannel, payload)
	}
}

func (s *Service) nowMillis() int64 {
	return clock.Now(s.clock).UTC().UnixMilli()
}

func (s *Service) ListSchemas() []runtimecfg.SchemaSpec {
	return s.schemas.Snapshot(s.localPolicy)
}

func (s *Service) LookupSchema(namespace string) (runtimecfg.SchemaSpec, bool) {
	return s.schemas.Lookup(namespace, s.localPolicy)
}

func (s *Service) ClusterStatus() runtimecfg.ClusterStatus {
	ep := s.activeEndpoint()
	return runtimecfg.ClusterStatus{
		AppliedSeq:      s.appliedSeq.Load(),
		RestartRequired: s.restartRequired.Load(),
		StoreID:         ep.ID,
		Driver:          ep.Driver,
	}
}

func (s *Service) Reload(ctx context.Context) (runtimecfg.ClusterStatus, error) {
	s.syncMu.Lock()
	s.markAllNamespacesDirtyLocked(0)
	st, err := s.syncLocked(ctx)
	s.syncMu.Unlock()
	s.notifyClusterMessage(ctx, wakeupMessage{Seq: st.AppliedSeq, Reload: true})
	return st, err
}

// SubscribeNamespace returns a live lock-free RawSnapshot synchronized with ConfigStore updates.
func (s *Service) SubscribeNamespace(namespace string) runtimecfg.RawSnapshot {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	snap, ok := s.snapshots[namespace]
	if !ok {
		snap = newLiveRawSnapshot()
		s.snapshots[namespace] = snap
	}
	if !ok && s.readyOK.Load() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := s.refreshNamespaceSnapshot(ctx, namespace); err != nil {
			s.recordDirtyLocked(namespace, 0)
			s.signalWakeup()
		}
	}
	return snap
}

func (s *Service) loadDecryptedRaw(ctx context.Context, namespace string) ([]byte, int64, bool, error) {
	b, rel, err := s.acquireBackend()
	if err != nil {
		return nil, 0, false, err
	}
	rec, found, err := b.GetNamespace(ctx, namespace)
	rel()
	if err != nil || !found {
		return nil, 0, found, err
	}
	if spec, ok := s.schemas.Lookup(namespace, s.localPolicy); ok {
		var box *ctrlcrypto.Box
		if schemaHasSensitiveFields(spec) {
			box, err = s.ensureBox()
			if err != nil {
				return nil, 0, false, err
			}
		}
		decrypted, err := schemas.DecryptValues(spec, rec.Values, box)
		if err != nil {
			return nil, 0, false, err
		}
		raw, err := json.Marshal(decrypted)
		if err != nil {
			return nil, 0, false, err
		}
		return raw, rec.Version, true, nil
	}
	if len(rec.RawJSON) > 0 {
		return slices.Clone(rec.RawJSON), rec.Version, true, nil
	}
	raw, err := json.Marshal(rec.Values)
	return raw, rec.Version, true, err
}

func (s *Service) GetRaw(ctx context.Context, namespace string) ([]byte, int64, bool, error) {
	if !schemas.ValidNamespace(namespace) {
		return nil, 0, false, runtimecfg.ErrInvalidInput
	}
	entry, err := hotcache.GetOrLoad(ctx, s.settingsCache, namespace, func(loadCtx context.Context) (cachedNamespace, error) {
		raw, ver, found, loadErr := s.loadDecryptedRaw(loadCtx, namespace)
		if loadErr != nil {
			return cachedNamespace{}, loadErr
		}
		return cachedNamespace{found: found, version: ver, raw: raw}, nil
	})
	if err != nil {
		return nil, 0, false, err
	}
	if !entry.found {
		return nil, 0, false, nil
	}
	return slices.Clone(entry.raw), entry.version, true, nil
}

func (s *Service) Evaluate(ctx context.Context, key string, subject runtimecfg.FlagSubject) (runtimecfg.FlagResult, error) {
	if !schemas.ValidFlagKey(key) {
		return runtimecfg.FlagResult{Key: key, Enabled: false, Reason: "not_found"}, nil
	}
	entry, err := hotcache.GetOrLoad(ctx, s.flagsCache, key, func(loadCtx context.Context) (cachedFlag, error) {
		b, rel, acqErr := s.acquireBackend()
		if acqErr != nil {
			return cachedFlag{}, acqErr
		}
		flag, found, loadErr := b.GetFlag(loadCtx, key)
		rel()
		if loadErr != nil {
			return cachedFlag{}, loadErr
		}
		return cachedFlag{found: found, flag: flag}, nil
	})
	if err != nil {
		return runtimecfg.FlagResult{}, err
	}
	if !entry.found {
		return runtimecfg.FlagResult{Key: key, Enabled: false, Reason: "not_found"}, nil
	}
	return EvaluateFlag(entry.flag, subject), nil
}

func (s *Service) GetNamespace(ctx context.Context, namespace string) (runtimecfg.NamespaceRecord, bool, error) {
	if !schemas.ValidNamespace(namespace) {
		return runtimecfg.NamespaceRecord{}, false, runtimecfg.ErrInvalidInput
	}
	b, rel, err := s.acquireBackend()
	if err != nil {
		return runtimecfg.NamespaceRecord{}, false, err
	}
	rec, found, err := b.GetNamespace(ctx, namespace)
	rel()
	if err != nil || !found {
		return rec, found, err
	}
	if spec, ok := s.schemas.Lookup(namespace, s.localPolicy); ok {
		rec.Values = schemas.RedactSensitive(spec, rec.Values)
		rec.RawJSON = redactRecordJSON(rec.Values)
	}
	return rec, true, nil
}

func (s *Service) PutNamespace(ctx context.Context, namespace string, values map[string]any, opts runtimecfg.PutNamespaceOptions) (runtimecfg.NamespaceRecord, error) {
	if !schemas.ValidNamespace(namespace) {
		return runtimecfg.NamespaceRecord{}, runtimecfg.ErrInvalidInput
	}
	spec, ok := s.schemas.Lookup(namespace, s.localPolicy)
	if !ok {
		return runtimecfg.NamespaceRecord{}, runtimecfg.ErrNotFound
	}
	var box *ctrlcrypto.Box
	if schemaHasSensitiveFields(spec) {
		var err error
		box, err = s.ensureBox()
		if err != nil {
			return runtimecfg.NamespaceRecord{}, err
		}
	}
	s.writeMu.RLock()
	b, rel, err := s.acquireBackend()
	if err != nil {
		s.writeMu.RUnlock()
		return runtimecfg.NamespaceRecord{}, err
	}
	cur, found, err := b.GetNamespace(ctx, namespace)
	if err != nil {
		rel()
		s.writeMu.RUnlock()
		return runtimecfg.NamespaceRecord{}, err
	}
	var existing map[string]any
	nextVersion := int64(1)
	if found {
		existing = cur.Values
		nextVersion = cur.Version + 1
	}
	sealedValues, reloadMode, issues, err := schemas.ValidateAndSeal(spec, values, existing, s.localPolicy, box)
	if err != nil {
		rel()
		s.writeMu.RUnlock()
		return runtimecfg.NamespaceRecord{}, err
	}
	if len(issues) > 0 {
		rel()
		s.writeMu.RUnlock()
		return runtimecfg.NamespaceRecord{}, &runtimecfg.ValidationError{Issues: issues}
	}
	raw, err := json.Marshal(sealedValues)
	if err != nil {
		rel()
		s.writeMu.RUnlock()
		return runtimecfg.NamespaceRecord{}, runtimecfg.ErrInvalidInput
	}
	now := s.nowMillis()
	note := strings.TrimSpace(opts.ChangeNote)
	rec := runtimecfg.NamespaceRecord{
		Namespace:      namespace,
		Version:        nextVersion,
		Values:         sealedValues,
		RawJSON:        raw,
		UpdatedBy:      opts.ActorAccountID,
		ChangeNote:     note,
		UpdatedAtMilli: now,
	}
	rev := runtimecfg.NamespaceRevision{
		Namespace:      namespace,
		Version:        nextVersion,
		Values:         runtimecfg.CloneValues(sealedValues),
		RawJSON:        slices.Clone(raw),
		ActorAccountID: opts.ActorAccountID,
		ChangeNote:     note,
		Action:         "update",
		CreatedAtMilli: now,
	}
	if opts.ExpectedVersion != nil && *opts.ExpectedVersion != cur.Version {
		rel()
		s.writeMu.RUnlock()
		return runtimecfg.NamespaceRecord{}, runtimecfg.ErrVersionConflict
	}
	seq, err := b.SaveNamespace(ctx, rec, rev, &cur.Version, reloadMode)
	rel()
	s.writeMu.RUnlock()
	if err != nil {
		return runtimecfg.NamespaceRecord{}, err
	}
	// The revision is durable even when a local subscriber cannot refresh.
	// A prepared resource cutover must finish before its write barrier opens.
	rec.Values = schemas.RedactSensitive(spec, rec.Values)
	rec.RawJSON = redactRecordJSON(rec.Values)
	return rec, s.applyCommitted(ctx, seq)
}

func (s *Service) ListNamespaceRevisions(ctx context.Context, namespace string, page, pageSize int) ([]runtimecfg.NamespaceRevision, int64, error) {
	if !schemas.ValidNamespace(namespace) {
		return nil, 0, runtimecfg.ErrInvalidInput
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	b, rel, err := s.acquireBackend()
	if err != nil {
		return nil, 0, err
	}
	revs, total, err := b.ListNamespaceRevisions(ctx, namespace, page, pageSize)
	rel()
	if err != nil {
		return nil, 0, err
	}
	if spec, ok := s.schemas.Lookup(namespace, s.localPolicy); ok {
		for i := range revs {
			revs[i].Values = schemas.RedactSensitive(spec, revs[i].Values)
			revs[i].RawJSON = redactRecordJSON(revs[i].Values)
		}
	}
	return revs, total, nil
}

func (s *Service) RollbackNamespace(ctx context.Context, namespace string, targetVersion int64, actorAccountID, changeNote string) (runtimecfg.NamespaceRecord, error) {
	if !schemas.ValidNamespace(namespace) || targetVersion < 1 {
		return runtimecfg.NamespaceRecord{}, runtimecfg.ErrInvalidInput
	}
	spec, ok := s.schemas.Lookup(namespace, s.localPolicy)
	if !ok {
		return runtimecfg.NamespaceRecord{}, runtimecfg.ErrNotFound
	}
	for _, f := range spec.Fields {
		if f.LockedLocal {
			return runtimecfg.NamespaceRecord{}, fmt.Errorf("%w: %s.%s", runtimecfg.ErrFieldLockedLocal, namespace, f.Key)
		}
	}
	s.writeMu.RLock()
	b, rel, err := s.acquireBackend()
	if err != nil {
		s.writeMu.RUnlock()
		return runtimecfg.NamespaceRecord{}, err
	}
	target, found, err := b.GetNamespaceRevision(ctx, namespace, targetVersion)
	if err != nil {
		rel()
		s.writeMu.RUnlock()
		return runtimecfg.NamespaceRecord{}, err
	}
	if !found {
		rel()
		s.writeMu.RUnlock()
		return runtimecfg.NamespaceRecord{}, runtimecfg.ErrRevisionNotFound
	}
	cur, hasCur, err := b.GetNamespace(ctx, namespace)
	if err != nil {
		rel()
		s.writeMu.RUnlock()
		return runtimecfg.NamespaceRecord{}, err
	}
	nextVersion := target.Version + 1
	if hasCur && cur.Version >= nextVersion {
		nextVersion = cur.Version + 1
	}
	raw := target.RawJSON
	if len(raw) == 0 {
		raw, err = json.Marshal(target.Values)
		if err != nil {
			rel()
			s.writeMu.RUnlock()
			return runtimecfg.NamespaceRecord{}, err
		}
	}
	now := s.nowMillis()
	note := strings.TrimSpace(changeNote)
	rec := runtimecfg.NamespaceRecord{
		Namespace:      namespace,
		Version:        nextVersion,
		Values:         runtimecfg.CloneValues(target.Values),
		RawJSON:        slices.Clone(raw),
		UpdatedBy:      actorAccountID,
		ChangeNote:     note,
		UpdatedAtMilli: now,
	}
	rev := runtimecfg.NamespaceRevision{
		Namespace:      namespace,
		Version:        nextVersion,
		Values:         runtimecfg.CloneValues(target.Values),
		RawJSON:        slices.Clone(raw),
		ActorAccountID: actorAccountID,
		ChangeNote:     note,
		Action:         "rollback",
		RestoredFrom:   targetVersion,
		CreatedAtMilli: now,
	}
	seq, err := b.SaveNamespace(ctx, rec, rev, &cur.Version, runtimecfg.ReloadHot)
	rel()
	s.writeMu.RUnlock()
	if err != nil {
		return runtimecfg.NamespaceRecord{}, err
	}
	if err := s.applyCommitted(ctx, seq); err != nil {
		return runtimecfg.NamespaceRecord{}, err
	}
	rec.Values = schemas.RedactSensitive(spec, rec.Values)
	rec.RawJSON = redactRecordJSON(rec.Values)
	return rec, nil
}

func (s *Service) ListFlags(ctx context.Context, page, pageSize int) ([]runtimecfg.FeatureFlag, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	b, rel, err := s.acquireBackend()
	if err != nil {
		return nil, 0, err
	}
	defer rel()
	return b.ListFlags(ctx, page, pageSize)
}

func (s *Service) GetFlag(ctx context.Context, key string) (runtimecfg.FeatureFlag, bool, error) {
	if !schemas.ValidFlagKey(key) {
		return runtimecfg.FeatureFlag{}, false, runtimecfg.ErrInvalidInput
	}
	b, rel, err := s.acquireBackend()
	if err != nil {
		return runtimecfg.FeatureFlag{}, false, err
	}
	defer rel()
	return b.GetFlag(ctx, key)
}

func (s *Service) CreateFlag(ctx context.Context, in runtimecfg.CreateFlagInput) (runtimecfg.FeatureFlag, error) {
	key := strings.TrimSpace(in.Key)
	if !schemas.ValidFlagKey(key) || in.RolloutPercent < 0 || in.RolloutPercent > 100 {
		return runtimecfg.FeatureFlag{}, runtimecfg.ErrInvalidInput
	}
	now := s.nowMillis()
	flag := runtimecfg.FeatureFlag{
		Key:            key,
		Description:    strings.TrimSpace(in.Description),
		Enabled:        in.Enabled,
		KillSwitch:     in.KillSwitch,
		RolloutPercent: in.RolloutPercent,
		AllowRoles:     normalizeRoles(in.AllowRoles),
		AllowUIDs:      normalizeUIDs(in.AllowUIDs),
		DenyUIDs:       normalizeUIDs(in.DenyUIDs),
		Variant:        strings.TrimSpace(in.Variant),
		Version:        1,
		UpdatedBy:      in.ActorAccountID,
		CreatedAtMilli: now,
		UpdatedAtMilli: now,
	}
	rev := runtimecfg.FeatureFlagRevision{
		Key: key, Version: 1, Snapshot: flag, ActorAccountID: in.ActorAccountID,
		Action: "create", Reason: strings.TrimSpace(in.Reason), CreatedAtMilli: now,
	}
	s.writeMu.RLock()
	b, rel, err := s.acquireBackend()
	if err != nil {
		s.writeMu.RUnlock()
		return runtimecfg.FeatureFlag{}, err
	}
	seq, err := b.InsertFlag(ctx, flag, rev)
	rel()
	s.writeMu.RUnlock()
	if err != nil {
		return runtimecfg.FeatureFlag{}, err
	}
	if err := s.applyCommitted(ctx, seq); err != nil {
		return runtimecfg.FeatureFlag{}, err
	}
	return flag, nil
}

func (s *Service) UpdateFlag(ctx context.Context, key string, in runtimecfg.PatchFlagInput) (runtimecfg.FeatureFlag, error) {
	key = strings.TrimSpace(key)
	if !schemas.ValidFlagKey(key) {
		return runtimecfg.FeatureFlag{}, runtimecfg.ErrInvalidInput
	}
	s.writeMu.RLock()
	b, rel, err := s.acquireBackend()
	if err != nil {
		s.writeMu.RUnlock()
		return runtimecfg.FeatureFlag{}, err
	}
	cur, found, err := b.GetFlag(ctx, key)
	if err != nil {
		rel()
		s.writeMu.RUnlock()
		return runtimecfg.FeatureFlag{}, err
	}
	if !found {
		rel()
		s.writeMu.RUnlock()
		return runtimecfg.FeatureFlag{}, runtimecfg.ErrNotFound
	}
	prevVer := cur.Version
	if in.Description != nil {
		cur.Description = strings.TrimSpace(*in.Description)
	}
	if in.Enabled != nil {
		cur.Enabled = *in.Enabled
	}
	if in.KillSwitch != nil {
		cur.KillSwitch = *in.KillSwitch
	}
	if in.RolloutPercent != nil {
		if *in.RolloutPercent < 0 || *in.RolloutPercent > 100 {
			rel()
			s.writeMu.RUnlock()
			return runtimecfg.FeatureFlag{}, runtimecfg.ErrInvalidInput
		}
		cur.RolloutPercent = *in.RolloutPercent
	}
	if in.AllowRoles != nil {
		cur.AllowRoles = normalizeRoles(*in.AllowRoles)
	}
	if in.AllowUIDs != nil {
		cur.AllowUIDs = normalizeUIDs(*in.AllowUIDs)
	}
	if in.DenyUIDs != nil {
		cur.DenyUIDs = normalizeUIDs(*in.DenyUIDs)
	}
	if in.Variant != nil {
		cur.Variant = strings.TrimSpace(*in.Variant)
	}
	now := s.nowMillis()
	cur.Version++
	cur.UpdatedBy = in.ActorAccountID
	cur.UpdatedAtMilli = now
	rev := runtimecfg.FeatureFlagRevision{
		Key: key, Version: cur.Version, Snapshot: cur, ActorAccountID: in.ActorAccountID,
		Action: "update", Reason: strings.TrimSpace(in.Reason), CreatedAtMilli: now,
	}
	seq, err := b.SaveFlag(ctx, cur, rev, &prevVer)
	rel()
	s.writeMu.RUnlock()
	if err != nil {
		return runtimecfg.FeatureFlag{}, err
	}
	if err := s.applyCommitted(ctx, seq); err != nil {
		return runtimecfg.FeatureFlag{}, err
	}
	return cur, nil
}

func (s *Service) DeleteFlag(ctx context.Context, key, actorAccountID, reason string) error {
	key = strings.TrimSpace(key)
	if !schemas.ValidFlagKey(key) {
		return runtimecfg.ErrInvalidInput
	}
	s.writeMu.RLock()
	b, rel, err := s.acquireBackend()
	if err != nil {
		s.writeMu.RUnlock()
		return err
	}
	cur, found, err := b.GetFlag(ctx, key)
	if err != nil {
		rel()
		s.writeMu.RUnlock()
		return err
	}
	if !found {
		rel()
		s.writeMu.RUnlock()
		return runtimecfg.ErrNotFound
	}
	now := s.nowMillis()
	rev := runtimecfg.FeatureFlagRevision{
		Key: key, Version: cur.Version + 1, Snapshot: cur, ActorAccountID: actorAccountID,
		Action: "delete", Reason: strings.TrimSpace(reason), CreatedAtMilli: now,
	}
	seq, err := b.DeleteFlag(ctx, key, rev)
	rel()
	s.writeMu.RUnlock()
	if err != nil {
		return err
	}
	return s.applyCommitted(ctx, seq)
}

func (s *Service) SetKillSwitch(ctx context.Context, key string, active bool, actorAccountID, reason string) (runtimecfg.FeatureFlag, error) {
	key = strings.TrimSpace(key)
	if !schemas.ValidFlagKey(key) {
		return runtimecfg.FeatureFlag{}, runtimecfg.ErrInvalidInput
	}
	s.writeMu.RLock()
	b, rel, err := s.acquireBackend()
	if err != nil {
		s.writeMu.RUnlock()
		return runtimecfg.FeatureFlag{}, err
	}
	cur, found, err := b.GetFlag(ctx, key)
	if err != nil {
		rel()
		s.writeMu.RUnlock()
		return runtimecfg.FeatureFlag{}, err
	}
	if !found {
		rel()
		s.writeMu.RUnlock()
		return runtimecfg.FeatureFlag{}, runtimecfg.ErrNotFound
	}
	prevVer := cur.Version
	now := s.nowMillis()
	cur.KillSwitch = active
	cur.Version++
	cur.UpdatedBy = actorAccountID
	cur.UpdatedAtMilli = now
	rev := runtimecfg.FeatureFlagRevision{
		Key: key, Version: cur.Version, Snapshot: cur, ActorAccountID: actorAccountID,
		Action: "kill_switch", Reason: strings.TrimSpace(reason), CreatedAtMilli: now,
	}
	seq, err := b.SaveFlag(ctx, cur, rev, &prevVer)
	rel()
	s.writeMu.RUnlock()
	if err != nil {
		return runtimecfg.FeatureFlag{}, err
	}
	if err := s.applyCommitted(ctx, seq); err != nil {
		return runtimecfg.FeatureFlag{}, err
	}
	return cur, nil
}

var _ runtimecfg.SealedBackupStore = (*Service)(nil)

// ExportSealedNamespaces exports the raw ciphertext-sealed JSON documents for all stored
// configuration namespaces without redacting sensitive envelopes to "********".
func (s *Service) ExportSealedNamespaces(ctx context.Context) (string, []runtimecfg.SealedNamespaceSnapshot, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	activeKeyID, _, _ := s.KeyringInfo()

	b, rel, err := s.acquireBackend()
	if err != nil {
		return "", nil, err
	}
	defer rel()

	specs := s.schemas.Snapshot(s.localPolicy)
	snapshots := make([]runtimecfg.SealedNamespaceSnapshot, 0, len(specs))
	for _, spec := range specs {
		rec, found, gErr := b.GetNamespace(ctx, spec.Namespace)
		if gErr != nil {
			return "", nil, gErr
		}
		if !found || (len(rec.Values) == 0 && len(rec.RawJSON) == 0) {
			continue
		}
		rawJSON := rec.RawJSON
		if len(rawJSON) == 0 {
			var mErr error
			rawJSON, mErr = json.Marshal(rec.Values)
			if mErr != nil {
				return "", nil, mErr
			}
		}
		snapshots = append(snapshots, runtimecfg.SealedNamespaceSnapshot{
			Namespace:      spec.Namespace,
			Version:        rec.Version,
			RawSealedJSON:  slices.Clone(rawJSON),
			UpdatedBy:      rec.UpdatedBy,
			ChangeNote:     rec.ChangeNote,
			UpdatedAtMilli: rec.UpdatedAtMilli,
		})
	}
	return activeKeyID, snapshots, nil
}

// RestoreSealedNamespaces validates and restores raw ciphertext-sealed namespace documents
// losslessly across clean-node or disaster-recovery restores.
func (s *Service) RestoreSealedNamespaces(ctx context.Context, snapshots []runtimecfg.SealedNamespaceSnapshot, actorAccountID string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(snapshots) == 0 {
		return nil
	}

	type preparedNamespace struct {
		namespace       string
		expectedVersion int64
		nextVersion     int64
		values          map[string]any
		rawJSON         []byte
		reloadMode      runtimecfg.ReloadMode
		changeNote      string
	}

	actor := strings.TrimSpace(actorAccountID)
	if actor == "" {
		actor = "system.storage.restore"
	}

	s.writeMu.RLock()
	b, rel, err := s.acquireBackend()
	if err != nil {
		s.writeMu.RUnlock()
		return err
	}
	released := false
	unlockAndRelease := func() {
		if !released {
			released = true
			rel()
			s.writeMu.RUnlock()
		}
	}
	defer unlockAndRelease()

	prepared := make([]preparedNamespace, 0, len(snapshots))
	for _, snap := range snapshots {
		ns := strings.TrimSpace(snap.Namespace)
		if !schemas.ValidNamespace(ns) {
			return runtimecfg.ErrInvalidInput
		}
		spec, ok := s.schemas.Lookup(ns, s.localPolicy)
		if !ok {
			// Retired historical namespace no longer registered in active binary schema catalog.
			continue
		}
		if len(snap.RawSealedJSON) == 0 {
			continue
		}
		var rawValues map[string]any
		if uErr := json.Unmarshal(snap.RawSealedJSON, &rawValues); uErr != nil {
			return fmt.Errorf("decode sealed namespace %q: %w", ns, uErr)
		}
		if rawValues == nil {
			return fmt.Errorf("%w: nil sealed document for namespace %q", runtimecfg.ErrInvalidInput, ns)
		}

		cur, found, gErr := b.GetNamespace(ctx, ns)
		if gErr != nil {
			return gErr
		}
		var existing map[string]any
		var expectedVer int64
		nextVer := int64(1)
		if found {
			existing = cur.Values
			expectedVer = cur.Version
			nextVer = cur.Version + 1
		} else if snap.Version > 1 {
			nextVer = snap.Version
		}

		var box *ctrlcrypto.Box
		if schemaHasSensitiveFields(spec) {
			box, err = s.ensureBox()
			if err != nil {
				return err
			}
		}
		sealedValues, reloadMode, vErr := schemas.ValidateAndRestoreSealed(spec, rawValues, existing, s.localPolicy, box)
		if vErr != nil {
			return vErr
		}
		rawJSON, mErr := json.Marshal(sealedValues)
		if mErr != nil {
			return mErr
		}
		note := strings.TrimSpace(snap.ChangeNote)
		if note == "" {
			note = "restore sealed backup snapshot"
		} else {
			note = "restore backup: " + note
		}
		prepared = append(prepared, preparedNamespace{
			namespace:       ns,
			expectedVersion: expectedVer,
			nextVersion:     nextVer,
			values:          sealedValues,
			rawJSON:         rawJSON,
			reloadMode:      reloadMode,
			changeNote:      note,
		})
	}

	now := s.nowMillis()
	var maxSeq int64
	for _, item := range prepared {
		expected := item.expectedVersion
		rec := runtimecfg.NamespaceRecord{
			Namespace:      item.namespace,
			Version:        item.nextVersion,
			Values:         item.values,
			RawJSON:        item.rawJSON,
			UpdatedBy:      actor,
			ChangeNote:     item.changeNote,
			UpdatedAtMilli: now,
		}
		rev := runtimecfg.NamespaceRevision{
			Namespace:      item.namespace,
			Version:        item.nextVersion,
			Values:         runtimecfg.CloneValues(item.values),
			RawJSON:        slices.Clone(item.rawJSON),
			ActorAccountID: actor,
			ChangeNote:     item.changeNote,
			Action:         "update",
			CreatedAtMilli: now,
		}
		seq, sErr := b.SaveNamespace(ctx, rec, rev, &expected, item.reloadMode)
		if sErr != nil {
			return fmt.Errorf("persist restored namespace %q: %w", item.namespace, sErr)
		}
		if seq > maxSeq {
			maxSeq = seq
		}
	}
	unlockAndRelease()

	if maxSeq > 0 {
		return s.applyCommitted(ctx, maxSeq)
	}
	return nil
}
