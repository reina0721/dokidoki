package pool

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/extensions/system/docstore/internal/session"
	"github.com/reina0721/dokidoki/backend/extensions/system/docstore/internal/setup"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type managedDocStore struct {
	endpoint storageport.Endpoint
	cfg      Config
	ready    atomic.Pointer[mongo.Database]
}

// Registry manages deduplicated multi-instance MongoDB pools routed through storage.topology@1.
// Distinct logical databases sharing identical cluster URI + auth + TLS reuse one underlying
// *mongo.Client while keeping per-store *mongo.Database publications and owner-scoped firewalls isolated.
type Registry struct {
	router   storageport.Router
	setups   *setup.Collection
	observer telemetry.Observer

	mu     sync.Mutex
	needed map[string]storageport.Endpoint
	stores map[string]*managedDocStore
}

func NewRegistry(router storageport.Router, setups *setup.Collection, observer telemetry.Observer) *Registry {
	return &Registry{
		router:   router,
		setups:   setups,
		observer: observer,
		needed:   map[string]storageport.Endpoint{},
		stores:   map[string]*managedDocStore{},
	}
}

func endpointToConfig(ep storageport.Endpoint) (Config, error) {
	timeout := 8 * time.Second
	if ep.Timeout != "" {
		d, err := time.ParseDuration(ep.Timeout)
		if err != nil || d <= 0 {
			return Config{}, fmt.Errorf("store %q: invalid timeout %q", ep.ID, ep.Timeout)
		}
		timeout = d
	}
	maxPool := ep.MaxPoolSize
	if maxPool == 0 {
		maxPool = 100
	}
	tlsCfg, err := clientTLS(ep.TLSCA, ep.TLSCert, ep.TLSKey)
	if err != nil {
		return Config{}, fmt.Errorf("store %q: invalid TLS configuration", ep.ID)
	}
	if strings.TrimSpace(ep.URI) == "" || strings.TrimSpace(ep.Database) == "" {
		return Config{}, fmt.Errorf("store %q: document store requires uri and database", ep.ID)
	}
	return Config{
		URI:         ep.URI,
		Name:        ep.Database,
		Username:    ep.Username,
		Password:    ep.Password,
		AppName:     "DokiDoki",
		TLS:         tlsCfg,
		MaxPoolSize: maxPool,
		Timeout:     timeout,
	}, nil
}

func (r *Registry) resolveScope(scope spi.ConsumerScope) (storageport.Endpoint, bool, error) {
	switch scope.ManifestID {
	case "system.jobs":
		ep, ok := r.router.ResolveRole(storageport.RoleJobs)
		if !ok || ep.Kind != storageport.KindDocument {
			return storageport.Endpoint{}, false, nil
		}
		return ep, true, nil
	case "system.auditstore":
		ep, ok := r.router.ResolveRole(storageport.RoleAudit)
		if !ok {
			ep, ok = r.router.ResolveRole(storageport.RoleDefault)
		}
		if !ok || ep.Kind != storageport.KindDocument {
			return storageport.Endpoint{}, false, nil
		}
		return ep, true, nil
	case "system.docstore":
		ep, ok := r.router.ResolveRole(storageport.RoleDefault)
		if !ok || ep.Kind != storageport.KindDocument {
			return storageport.Endpoint{}, false, nil
		}
		return ep, true, nil
	}
	ep, err := r.router.ResolveExtension(scope.ManifestID, scope.Group, storageport.KindDocument)
	if err != nil {
		if errors.Is(err, storageport.ErrSlotUnbound) {
			return storageport.Endpoint{}, false, nil
		}
		return storageport.Endpoint{}, false, err
	}
	return ep, true, nil
}

func (r *Registry) ensureStoreSlot(ep storageport.Endpoint) (*managedDocStore, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if ms, ok := r.stores[ep.ID]; ok {
		return ms, nil
	}
	cfg, err := endpointToConfig(ep)
	if err != nil {
		return nil, err
	}
	ms := &managedDocStore{endpoint: ep.Clone(), cfg: cfg}
	r.needed[ep.ID] = ep.Clone()
	r.stores[ep.ID] = ms
	return ms, nil
}

// BindConnection returns a consumer-scoped opaque document connection routed by storage.topology@1.
func (r *Registry) BindConnection(scope spi.ConsumerScope) (docconn.Connection, error) {
	ep, ok, err := r.resolveScope(scope)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	ms, err := r.ensureStoreSlot(ep)
	if err != nil {
		return nil, err
	}
	owner := scope.ManifestID
	if owner == "" {
		owner = scope.UnitID
	}
	return docconn.NewScoped(owner, ep.ID, ms.ready.Load), nil
}

// BindTransactor returns an owner-isolated document transactor bound to scope's routed store.
func (r *Registry) BindTransactor(scope spi.ConsumerScope) (transaction.Transactor, error) {
	conn, err := r.BindConnection(scope)
	if err != nil || conn == nil {
		return nil, err
	}
	return &scopedDocTransactor{conn: conn, observer: r.observer}, nil
}

type scopedDocTransactor struct {
	conn     docconn.Connection
	observer telemetry.Observer
}

func (t *scopedDocTransactor) Within(ctx context.Context, fn func(context.Context) error) error {
	db := docconn.Database(t.conn)
	owner := docconn.Owner(t.conn)
	if t.observer == nil {
		return session.WithinScoped(ctx, owner, db, fn)
	}
	s := mongo.SessionFromContext(ctx)
	if s != nil && db != nil && s.Client() == db.Client() && s.TransactionRunning() && transaction.OwnerFrom(ctx) == owner {
		return session.WithinScoped(ctx, owner, db, fn)
	}
	traced, end := t.observer.Start(ctx, "docstore.transaction")
	err := session.WithinScoped(traced, owner, db, fn)
	if err != nil && ctx.Err() != nil {
		end(ctx.Err())
	} else if err != nil {
		end(errObservedTransaction)
	} else {
		end(nil)
	}
	return err
}

func clientGroupKey(ep storageport.Endpoint) string {
	return strings.Join([]string{ep.URI, ep.Username, ep.Password, ep.TLSCA, ep.TLSCert, ep.TLSKey}, "\x00")
}

// InitBudget computes the preparation startup budget across all unique document
// store clusters declared in the topology, preserving the 3*timeout contract per
// cluster with overflow saturation.
func (r *Registry) InitBudget() (time.Duration, error) {
	if r == nil || r.router == nil {
		return 0, nil
	}
	byCluster := map[string]time.Duration{}
	for _, ep := range r.router.StoresByKind(storageport.KindDocument) {
		timeout := 8 * time.Second
		if ep.Timeout != "" {
			d, err := time.ParseDuration(ep.Timeout)
			if err != nil {
				return 0, &configport.FieldError{Field: "DATABASE_TIMEOUT"}
			}
			timeout = d
		}
		budget, err := (Config{Timeout: timeout}).initBudget()
		if err != nil {
			return 0, err
		}
		ck := clientGroupKey(ep)
		if budget > byCluster[ck] {
			byCluster[ck] = budget
		}
	}
	var total time.Duration
	for _, budget := range byCluster {
		if budget > math.MaxInt64-total {
			return math.MaxInt64, nil
		}
		total += budget
	}
	return total, nil
}

func (r *Registry) Init(ctx context.Context, resources host.ResourceScope, _ host.TaskScope) error {
	scopedEntries := r.setups.FreezeScoped()
	setupsByStore := map[string][]setup.ScopedEntry{}
	for _, se := range scopedEntries {
		ep, ok, err := r.resolveScope(se.Scope)
		if err != nil {
			return fmt.Errorf("docstore setup %q: %w", se.Entry.ID, err)
		}
		if !ok {
			continue
		}
		if _, err := r.ensureStoreSlot(ep); err != nil {
			return fmt.Errorf("docstore setup %q: %w", se.Entry.ID, err)
		}
		setupsByStore[ep.ID] = append(setupsByStore[ep.ID], se)
	}

	r.mu.Lock()
	ids := slices.Sorted(maps.Keys(r.needed))
	r.mu.Unlock()

	if len(ids) == 0 {
		return nil
	}

	clients := map[string]*mongo.Client{}
	for _, id := range ids {
		r.mu.Lock()
		ms := r.stores[id]
		r.mu.Unlock()

		ck := clientGroupKey(ms.endpoint)
		client, ok := clients[ck]
		if !ok {
			budget, err := ms.cfg.initBudget()
			if err != nil {
				return err
			}
			opts := clientOptions(ms.cfg)
			if r.observer != nil {
				opts.SetMonitor(commandMonitor(r.observer))
				opts.SetPoolMonitor(checkoutMonitor(r.observer))
			}
			var connErr error
			client, connErr = mongo.Connect(opts)
			if connErr != nil {
				return fmt.Errorf("connect docstore %q: %w", id, connErr)
			}
			clientRef := client
			storeID := id
			if err := resources.Defer("docstore-client-"+storeID, func(stop context.Context) error {
				r.mu.Lock()
				for _, st := range r.stores {
					if cur := st.ready.Load(); cur != nil && cur.Client() == clientRef {
						st.ready.CompareAndSwap(cur, nil)
					}
				}
				r.mu.Unlock()
				return disconnect(stop, clientRef)
			}); err != nil {
				return errors.Join(err, disconnect(context.WithoutCancel(ctx), clientRef))
			}
			pingCtx, cancel := context.WithTimeout(ctx, budget)
			pingErr := client.Ping(pingCtx, readpref.Primary())
			cancel()
			if pingErr != nil {
				return fmt.Errorf("docstore %q primary unavailable or authentication failed", id)
			}
			clients[ck] = client
		}

		db := client.Database(ms.cfg.Name)
		budget, err := ms.cfg.initBudget()
		if err != nil {
			return err
		}
		setupCtx, cancel := context.WithTimeout(ctx, budget)
		for _, se := range setupsByStore[id] {
			owner := se.Scope.ManifestID
			if owner == "" {
				owner = se.Scope.UnitID
			}
			if err := setup.RunScoped(setupCtx, owner, id, db, []setup.Entry{se.Entry}); err != nil {
				cancel()
				return err
			}
		}
		cancel()
		ms.ready.Store(db)
	}
	return nil
}

// Probe verifies primary write-readiness across all active document store pools.
func (r *Registry) Probe(ctx context.Context) error {
	r.mu.Lock()
	ids := slices.Sorted(maps.Keys(r.stores))
	list := make([]*managedDocStore, 0, len(ids))
	for _, id := range ids {
		list = append(list, r.stores[id])
	}
	r.mu.Unlock()

	if len(list) == 0 {
		return nil
	}
	checkedClients := map[*mongo.Client]bool{}
	var errs []error
	for _, ms := range list {
		db := ms.ready.Load()
		if db == nil {
			errs = append(errs, fmt.Errorf("docstore %q unavailable", ms.endpoint.ID))
			continue
		}
		if checkedClients[db.Client()] {
			continue
		}
		checkedClients[db.Client()] = true
		if err := CheckPrimary(ctx, db); err != nil {
			errs = append(errs, fmt.Errorf("docstore %q primary probe failed: %w", ms.endpoint.ID, err))
		}
	}
	return errors.Join(errs...)
}
