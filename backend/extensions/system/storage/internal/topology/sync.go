package topology

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

const (
	Namespace             = "system.topology"
	NamespaceBackupPolicy = "system.backup.policy"
	NamespaceMigrations   = "system.migrations"
	FieldStoresJSON       = "stores_json"
	FieldPoolsJSON        = "pools_json"
	FieldCordonedStores   = "cordoned_stores"
	FieldBindingsJSON     = "bindings_json"
	FieldClusterMode      = "cluster_mode"
)

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "system.topology".
// stores_json is marked Sensitive so ConfigStore encrypts all endpoint credentials at rest
// with AES-256-GCM while cluster_mode stays pinned to Tier 0 local bootstrap configuration.
func SchemaSpec() runtimecfg.SchemaSpec {
	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "system.storage",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            FieldStoresJSON,
				Type:           runtimecfg.TypeString,
				Default:        "{}",
				Sensitive:      true,
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				Group:          "infrastructure",
				DescriptionKey: "system.topology.stores_json",
			},
			{
				Key:            FieldPoolsJSON,
				Type:           runtimecfg.TypeString,
				Default:        "{}",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				Group:          "infrastructure",
				DescriptionKey: "system.topology.pools_json",
			},
			{
				Key:            FieldCordonedStores,
				Type:           runtimecfg.TypeStringList,
				Default:        []string{},
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				Group:          "infrastructure",
				DescriptionKey: "system.topology.cordoned_stores",
			},
			{
				Key:            FieldBindingsJSON,
				Type:           runtimecfg.TypeString,
				Default:        "{}",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				Group:          "infrastructure",
				DescriptionKey: "system.topology.bindings_json",
			},
			{
				Key:            FieldClusterMode,
				Type:           runtimecfg.TypeString,
				Default:        string(storageport.ClusterSingleNode),
				HotReload:      false,
				ReloadMode:     runtimecfg.ReloadBootstrapOnly,
				LockedLocal:    true,
				Group:          "infrastructure",
				DescriptionKey: "system.topology.cluster_mode",
			},
		},
	}
}

// BackupPolicySchemaSpec declares the runtimecfg.schemas@1 specification for "system.backup.policy".
func BackupPolicySchemaSpec() runtimecfg.SchemaSpec {
	return runtimecfg.SchemaSpec{
		Namespace: NamespaceBackupPolicy,
		Owner:     "system.storage",
		Fields: []runtimecfg.FieldSpec{
			{Key: "enabled", Type: runtimecfg.TypeBool, Default: false, HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "backup", DescriptionKey: "system.backup.policy.enabled"},
			{Key: "cronSchedule", Type: runtimecfg.TypeString, Default: "0 3 * * *", HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "backup", DescriptionKey: "system.backup.policy.cronSchedule"},
			{Key: "includeBlobs", Type: runtimecfg.TypeBool, Default: false, HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "backup", DescriptionKey: "system.backup.policy.includeBlobs"},
			{Key: "verifyAfterBackup", Type: runtimecfg.TypeBool, Default: true, HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "backup", DescriptionKey: "system.backup.policy.verifyAfterBackup"},
			{Key: "targetBlobStoreId", Type: runtimecfg.TypeString, Default: "", HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "backup", DescriptionKey: "system.backup.policy.targetBlobStoreId"},
			{Key: "retainCount", Type: runtimecfg.TypeInt, Default: int64(14), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "backup", DescriptionKey: "system.backup.policy.retainCount"},
			{Key: "preUpdateHook", Type: runtimecfg.TypeBool, Default: true, HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "backup", DescriptionKey: "system.backup.policy.preUpdateHook"},
		},
	}
}

// MigrationsSchemaSpec declares the runtimecfg.schemas@1 specification for "system.migrations"
// used by distributed migration fencing leases, cross-process write freezes, and scheduled backup CAS slots.
func MigrationsSchemaSpec() runtimecfg.SchemaSpec {
	return runtimecfg.SchemaSpec{
		Namespace: NamespaceMigrations,
		Owner:     "system.storage",
		Fields: []runtimecfg.FieldSpec{
			{Key: "activeFenceId", Type: runtimecfg.TypeString, Default: "", HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "migration", DescriptionKey: "system.migrations.activeFenceId"},
			{Key: "fenceScope", Type: runtimecfg.TypeString, Default: "", HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "migration", DescriptionKey: "system.migrations.fenceScope"},
			{Key: "fenceExpiresAt", Type: runtimecfg.TypeInt, Default: int64(0), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "migration", DescriptionKey: "system.migrations.fenceExpiresAt"},
			{Key: "freezeToken", Type: runtimecfg.TypeString, Default: "", HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "migration", DescriptionKey: "system.migrations.freezeToken"},
			{Key: "freezeScopeKind", Type: runtimecfg.TypeString, Default: "", HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "migration", DescriptionKey: "system.migrations.freezeScopeKind"},
			{Key: "freezeTarget", Type: runtimecfg.TypeString, Default: "", HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "migration", DescriptionKey: "system.migrations.freezeTarget"},
			{Key: "freezeSourceStoreId", Type: runtimecfg.TypeString, Default: "", HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "migration", DescriptionKey: "system.migrations.freezeSourceStoreId"},
			{Key: "freezeSharedOwners", Type: runtimecfg.TypeStringList, Default: []string{}, HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "migration", DescriptionKey: "system.migrations.freezeSharedOwners"},
			{Key: "freezeExpiresAt", Type: runtimecfg.TypeInt, Default: int64(0), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "migration", DescriptionKey: "system.migrations.freezeExpiresAt"},
			{Key: "backupFenceId", Type: runtimecfg.TypeString, Default: "", HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "backup", DescriptionKey: "system.migrations.backupFenceId"},
			{Key: "backupFenceExpiresAt", Type: runtimecfg.TypeInt, Default: int64(0), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "backup", DescriptionKey: "system.migrations.backupFenceExpiresAt"},
			{Key: "backupLastSlotMinute", Type: runtimecfg.TypeInt, Default: int64(0), HotReload: true, ReloadMode: runtimecfg.ReloadHot, Group: "backup", DescriptionKey: "system.migrations.backupLastSlotMinute"},
		},
	}
}

type persistedTopologyDoc struct {
	StoresJSON     string   `json:"stores_json"`
	PoolsJSON      string   `json:"pools_json,omitempty"`
	CordonedStores []string `json:"cordoned_stores,omitempty"`
	BindingsJSON   string   `json:"bindings_json"`
}

func normalizeCordonedStores(src []string, stores map[string]storageport.Endpoint) []string {
	if len(src) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(src))
	out := make([]string, 0, len(src))
	for _, raw := range src {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		if stores != nil {
			if _, exists := stores[id]; !exists {
				continue
			}
		}
		seen[id] = true
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil
	}
	slices.Sort(out)
	return out
}

func encodeTopologyValues(top storageport.Topology) (map[string]any, error) {
	stores := top.Stores
	if stores == nil {
		stores = map[string]storageport.Endpoint{}
	}
	storesRaw, err := json.Marshal(stores)
	if err != nil {
		return nil, fmt.Errorf("marshal topology stores: %w", err)
	}
	pools := top.Pools
	if pools == nil {
		pools = map[string]storageport.StoragePool{}
	}
	poolsRaw, err := json.Marshal(pools)
	if err != nil {
		return nil, fmt.Errorf("marshal topology pools: %w", err)
	}
	bindingsRaw, err := json.Marshal(top.Bindings)
	if err != nil {
		return nil, fmt.Errorf("marshal topology bindings: %w", err)
	}
	cordoned := normalizeCordonedStores(top.CordonedStores, stores)
	if cordoned == nil {
		cordoned = []string{}
	}
	return map[string]any{
		FieldStoresJSON:     string(storesRaw),
		FieldPoolsJSON:      string(poolsRaw),
		FieldCordonedStores: cordoned,
		FieldBindingsJSON:   string(bindingsRaw),
	}, nil
}

func overlayPersistedTopology(current storageport.Topology, bootstrapConfigID string, raw []byte, version int64) (storageport.Topology, error) {
	var doc persistedTopologyDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return storageport.Topology{}, fmt.Errorf("decode %s document: %w", Namespace, err)
	}

	stores := map[string]storageport.Endpoint{}
	if trimmed := strings.TrimSpace(doc.StoresJSON); trimmed != "" {
		if err := json.Unmarshal([]byte(trimmed), &stores); err != nil {
			return storageport.Topology{}, fmt.Errorf("decode %s.%s: %w", Namespace, FieldStoresJSON, err)
		}
	}

	var pools map[string]storageport.StoragePool
	if trimmed := strings.TrimSpace(doc.PoolsJSON); trimmed != "" && trimmed != "{}" {
		pools = map[string]storageport.StoragePool{}
		if err := json.Unmarshal([]byte(trimmed), &pools); err != nil {
			return storageport.Topology{}, fmt.Errorf("decode %s.%s: %w", Namespace, FieldPoolsJSON, err)
		}
	}

	var bindings storageport.Bindings
	if trimmed := strings.TrimSpace(doc.BindingsJSON); trimmed != "" {
		if err := json.Unmarshal([]byte(trimmed), &bindings); err != nil {
			return storageport.Topology{}, fmt.Errorf("decode %s.%s: %w", Namespace, FieldBindingsJSON, err)
		}
	}

	next := storageport.Topology{
		Version:     version,
		ClusterMode: current.ClusterMode,
		Stores:      make(map[string]storageport.Endpoint, len(stores)+1),
		Bindings:    normalizeBindings(bindings),
	}
	if len(pools) > 0 {
		next.Pools = make(map[string]storageport.StoragePool, len(pools))
		for pid, p := range pools {
			key := strings.TrimSpace(pid)
			if key == "" {
				continue
			}
			cp := p.Clone()
			if strings.TrimSpace(cp.ID) == "" {
				cp.ID = key
			}
			next.Pools[key] = cp
		}
	}
	if next.ClusterMode == "" {
		next.ClusterMode = storageport.ClusterSingleNode
	}

	for id, ep := range stores {
		key := strings.TrimSpace(id)
		if key == "" {
			continue
		}
		epCopy := ep.Clone()
		if strings.TrimSpace(epCopy.ID) == "" {
			epCopy.ID = key
		}
		next.Stores[key] = epCopy
	}

	// Preserve Tier-0 bootstrap ConfigStore endpoint and binding intact across restarts and syncs.
	configID := strings.TrimSpace(bootstrapConfigID)
	if configID == "" {
		configID = current.Bindings.Config
	}
	if configID != "" {
		if bootEP, ok := current.Stores[configID]; ok {
			next.Stores[configID] = bootEP.Clone()
		}
		next.Bindings.Config = configID
	}
	next.CordonedStores = normalizeCordonedStores(doc.CordonedStores, next.Stores)

	return next, nil
}

// SyncOptions configures the storage topology ConfigStore synchronizer.
type SyncOptions struct {
	Router  storageport.Router
	Mutator RouterMutator
	Reader  runtimecfg.Reader
	Admin   runtimecfg.AdminStore
	Logger  *slog.Logger
}

// Syncer hydrates persisted topology overrides from ConfigStore on startup,
// seeds initial zero-config bootstrap stores on first boot, and applies
// cross-replica live updates via SnapshotProvider.SubscribeNamespace.
type Syncer struct {
	router  storageport.Router
	mutator RouterMutator
	reader  runtimecfg.Reader
	admin   runtimecfg.AdminStore
	logger  *slog.Logger

	unsubOnce sync.Once
	unsubMu   sync.Mutex
	unsubFn   func()
}

// NewSyncer constructs a Syncer without performing I/O.
func NewSyncer(opts SyncOptions) *Syncer {
	return &Syncer{
		router:  opts.Router,
		mutator: opts.Mutator,
		reader:  opts.Reader,
		admin:   opts.Admin,
		logger:  opts.Logger,
	}
}

// Init hydrates or seeds "system.topology" in ConfigStore and subscribes to live replica updates.
func (s *Syncer) Init(ctx context.Context, res host.ResourceScope, _ host.TaskScope) error {
	if s.router == nil || s.mutator == nil || s.reader == nil {
		return errors.New("system.storage.sync requires router, mutator, and runtimecfg reader")
	}
	var unsubs []func()
	addUnsub := func(fn func()) {
		if fn != nil {
			unsubs = append(unsubs, fn)
		}
	}
	bindUnsub := func() {
		s.unsubMu.Lock()
		s.unsubFn = func() {
			for i := len(unsubs) - 1; i >= 0; i-- {
				unsubs[i]()
			}
		}
		s.unsubMu.Unlock()
	}

	if obs, ok := s.reader.(runtimecfg.ControlEndpointObserver); ok && obs != nil {
		addUnsub(obs.WatchControlEndpoint(func(ep storageport.Endpoint) {
			if err := s.mutator.RebindBootstrapConfig(ep); err != nil && s.logger != nil {
				s.logger.Warn("failed to rebind router bootstrap config endpoint", "storeId", ep.ID, "error", err)
			}
		}))
	}

	if err := s.hydrateOrSeed(ctx); err != nil {
		bindUnsub()
		s.stopWatching()
		return err
	}
	if sp, ok := s.reader.(runtimecfg.SnapshotProvider); ok && sp != nil {
		rawSnap := sp.SubscribeNamespace(Namespace)
		if rawSnap != nil {
			if checked, ok := rawSnap.(runtimecfg.CheckedRawSnapshot); ok {
				addUnsub(checked.WatchRawChecked(s.applyRaw))
			} else {
				addUnsub(rawSnap.WatchRaw(func(raw []byte, version int64) {
					if err := s.applyRaw(context.Background(), raw, version); err != nil && s.logger != nil {
						s.logger.Warn("failed to apply synced storage topology update", "version", version, "error", err)
					}
				}))
			}
		}

		migSnap := sp.SubscribeNamespace(NamespaceMigrations)
		if migSnap != nil && migSnap == rawSnap {
			migSnap = nil
		}
		if migSnap != nil {
			if checked, ok := migSnap.(runtimecfg.CheckedRawSnapshot); ok {
				addUnsub(checked.WatchRawChecked(s.applyMigrationsRaw))
			} else {
				addUnsub(migSnap.WatchRaw(func(raw []byte, version int64) {
					if err := s.applyMigrationsRaw(context.Background(), raw, version); err != nil && s.logger != nil {
						s.logger.Warn("failed to apply synced storage write freeze", "version", version, "error", err)
					}
				}))
			}
		}

		bindUnsub()
		if res != nil {
			if err := res.Defer("storage-topology-sync-unsub", func(context.Context) error {
				s.stopWatching()
				return nil
			}); err != nil {
				s.stopWatching()
				return err
			}
		}

		if rawSnap != nil {
			// Close any gap between initial GetRaw and WatchRaw registration.
			if raw, ver := rawSnap.Raw(); len(raw) > 0 && ver > s.router.Snapshot().Version {
				if err := s.applyRaw(ctx, raw, ver); err != nil {
					s.stopWatching()
					return err
				}
			}
		}
		if migSnap != nil {
			if raw, ver := migSnap.Raw(); len(raw) > 0 {
				if err := s.applyMigrationsRaw(ctx, raw, ver); err != nil {
					s.stopWatching()
					return err
				}
			}
		}
	} else {
		bindUnsub()
	}
	return nil
}

// Quiesce detaches the ConfigStore live watcher during graceful shutdown.
func (s *Syncer) Quiesce(context.Context) error {
	s.stopWatching()
	return nil
}

func (s *Syncer) stopWatching() {
	s.unsubOnce.Do(func() {
		s.unsubMu.Lock()
		fn := s.unsubFn
		s.unsubFn = nil
		s.unsubMu.Unlock()
		if fn != nil {
			fn()
		}
	})
}

func (s *Syncer) hydrateOrSeed(ctx context.Context) error {
	raw, version, found, err := s.reader.GetRaw(ctx, Namespace)
	if err != nil {
		return fmt.Errorf("read %s from control config: %w", Namespace, err)
	}
	if found && len(raw) > 0 {
		return s.applyRaw(ctx, raw, version)
	}
	if s.admin == nil {
		return nil
	}

	initial := s.router.Snapshot()
	values, err := encodeTopologyValues(initial)
	if err != nil {
		return err
	}
	v0 := int64(0)
	rec, err := s.admin.PutNamespace(ctx, Namespace, values, runtimecfg.PutNamespaceOptions{
		ExpectedVersion: &v0,
		ActorAccountID:  "system.storage.sync",
		ChangeNote:      "seed initial bootstrap storage topology",
	})
	if err != nil {
		if errors.Is(err, runtimecfg.ErrVersionConflict) {
			// Another stateless replica seeded first; load and apply its persisted topology.
			raw, version, found, reloadErr := s.reader.GetRaw(ctx, Namespace)
			if reloadErr != nil {
				return fmt.Errorf("reload %s after concurrent seed: %w", Namespace, reloadErr)
			}
			if found && len(raw) > 0 {
				return s.applyRaw(ctx, raw, version)
			}
			return nil
		}
		return fmt.Errorf("seed initial %s namespace: %w", Namespace, err)
	}

	initial.Version = rec.Version
	return s.mutator.ApplyContext(ctx, initial)
}

func (s *Syncer) applyRaw(ctx context.Context, raw []byte, version int64) error {
	if len(raw) == 0 {
		return nil
	}
	next, err := overlayPersistedTopology(s.router.Snapshot(), s.mutator.BootstrapConfigStoreID(), raw, version)
	if err != nil {
		return err
	}
	return s.mutator.ApplyContext(ctx, next)
}

type persistedMigrationsDoc struct {
	FreezeToken         string   `json:"freezeToken"`
	FreezeScopeKind     string   `json:"freezeScopeKind"`
	FreezeTarget        string   `json:"freezeTarget"`
	FreezeSourceStoreID string   `json:"freezeSourceStoreId"`
	FreezeSharedOwners  []string `json:"freezeSharedOwners"`
	FreezeExpiresAt     int64    `json:"freezeExpiresAt"`
}

func (s *Syncer) applyMigrationsRaw(ctx context.Context, raw []byte, _ int64) error {
	if len(raw) == 0 {
		return s.mutator.ApplyWriteFreeze(ctx, storageport.WriteFreeze{})
	}
	var doc persistedMigrationsDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("decode %s document: %w", NamespaceMigrations, err)
	}
	return s.mutator.ApplyWriteFreeze(ctx, storageport.WriteFreeze{
		Token:         strings.TrimSpace(doc.FreezeToken),
		ScopeKind:     strings.TrimSpace(doc.FreezeScopeKind),
		Target:        strings.TrimSpace(doc.FreezeTarget),
		SourceStoreID: strings.TrimSpace(doc.FreezeSourceStoreID),
		SharedOwners:  doc.FreezeSharedOwners,
		ExpiresAt:     doc.FreezeExpiresAt,
	})
}
