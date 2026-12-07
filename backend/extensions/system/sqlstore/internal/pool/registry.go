// Package pool manages deduplicated physical SQL connection pools (SQLite and PostgreSQL),
// executes owner-routed schema preparations, and enforces owner-scoped transaction isolation.
package pool

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/internal/sqlconn"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	_ "modernc.org/sqlite"
)

type scopedSetup struct {
	scope spi.ConsumerScope
	entry sqlconn.Preparation
}

// SetupCollection collects relational schema preparations tagged with their owning ConsumerScope.
type SetupCollection struct {
	mu      sync.Mutex
	entries []scopedSetup
	sealed  bool
}

func NewSetupCollection() *SetupCollection { return &SetupCollection{} }

func (c *SetupCollection) Identity(item sqlconn.Preparation) string { return item.ID }

func (c *SetupCollection) AddSetup(item sqlconn.Preparation) error {
	return c.AddScopedSetup(spi.ConsumerScope{}, item)
}

func (c *SetupCollection) AddScopedSetup(scope spi.ConsumerScope, item sqlconn.Preparation) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sealed {
		return errors.New("sqlstore setup collection is sealed")
	}
	if strings.TrimSpace(item.ID) == "" || item.Ensure == nil {
		return fmt.Errorf("sqlstore setup %q requires ID and Ensure function", item.ID)
	}
	for _, old := range c.entries {
		if old.entry.ID == item.ID {
			return fmt.Errorf("duplicate sqlstore setup ID %q", item.ID)
		}
	}
	c.entries = append(c.entries, scopedSetup{scope: scope, entry: item})
	return nil
}

func (c *SetupCollection) freeze() []scopedSetup {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sealed = true
	ordered := slices.Clone(c.entries)
	slices.SortFunc(ordered, func(a, b scopedSetup) int {
		return cmp.Or(
			cmp.Compare(a.entry.Order, b.entry.Order),
			cmp.Compare(a.entry.Suborder, b.entry.Suborder),
			strings.Compare(a.entry.ID, b.entry.ID),
		)
	})
	return ordered
}

type managedPool struct {
	endpoint storageport.Endpoint
	ready    atomic.Pointer[sql.DB]
}

// Registry opens deduplicated physical relational pools referenced by bound consumers/setups.
type Registry struct {
	router storageport.Router
	setups *SetupCollection

	mu     sync.Mutex
	needed map[string]storageport.Endpoint
	pools  map[string]*managedPool
}

func NewRegistry(router storageport.Router, setups *SetupCollection) *Registry {
	return &Registry{
		router: router,
		setups: setups,
		needed: map[string]storageport.Endpoint{},
		pools:  map[string]*managedPool{},
	}
}

func (r *Registry) resolveScope(scope spi.ConsumerScope) (storageport.Endpoint, bool, error) {
	if scope.ManifestID == "system.jobs" {
		ep, ok := r.router.ResolveRole(storageport.RoleJobs)
		if !ok || ep.Kind != storageport.KindRelational {
			return storageport.Endpoint{}, false, nil
		}
		return ep, true, nil
	}
	if scope.ManifestID == "system.auditstore" {
		ep, ok := r.router.ResolveRole(storageport.RoleAudit)
		if !ok || ep.Kind != storageport.KindRelational {
			return storageport.Endpoint{}, false, nil
		}
		return ep, true, nil
	}
	ep, err := r.router.ResolveExtension(scope.ManifestID, scope.Group, storageport.KindRelational)
	if err != nil {
		if errors.Is(err, storageport.ErrSlotUnbound) || errors.Is(err, storageport.ErrEngineIncompatible) {
			return storageport.Endpoint{}, false, nil
		}
		return storageport.Endpoint{}, false, err
	}
	return ep, true, nil
}

func (r *Registry) ensurePoolSlot(ep storageport.Endpoint) *managedPool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.needed[ep.ID] = ep
	mp, ok := r.pools[ep.ID]
	if !ok {
		mp = &managedPool{endpoint: ep}
		r.pools[ep.ID] = mp
	}
	return mp
}

// BindConnection returns a consumer-scoped opaque SQL connection routed by storage.topology@1.
func (r *Registry) BindConnection(scope spi.ConsumerScope) (sqlconn.Connection, error) {
	ep, ok, err := r.resolveScope(scope)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	mp := r.ensurePoolSlot(ep)
	owner := scope.ManifestID
	if owner == "" {
		owner = scope.UnitID
	}
	return sqlconn.NewScoped(owner, ep.ID, ep.Driver, mp.ready.Load), nil
}

// BindTransactor returns an owner-isolated SQL transactor bound to scope's routed store.
func (r *Registry) BindTransactor(scope spi.ConsumerScope) (transaction.Transactor, error) {
	conn, err := r.BindConnection(scope)
	if err != nil || conn == nil {
		return nil, err
	}
	return &scopedTransactor{conn: conn}, nil
}

type scopedTransactor struct {
	conn sqlconn.Connection
}

func (t *scopedTransactor) Within(ctx context.Context, fn func(context.Context) error) error {
	if fn == nil {
		return errors.New("missing relational transaction callback")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	owner := sqlconn.Owner(t.conn)
	if activeOwner := transaction.OwnerFrom(ctx); activeOwner != "" {
		if activeOwner != owner {
			return transaction.ErrCrossOwnerTransaction
		}
		// Re-entrant transaction within the same extension owner reuses its own handle.
		return fn(ctx)
	}
	db := sqlconn.DB(t.conn)
	if db == nil {
		return sqlconn.ErrUnavailable
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	txCtx := transaction.WithHandle(ctx, owner, tx)
	if err := fn(txCtx); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Registry) Init(ctx context.Context, resources host.ResourceScope, _ host.TaskScope) error {
	entries := r.setups.freeze()
	setupsByStore := map[string][]scopedSetup{}
	for _, s := range entries {
		ep, ok, err := r.resolveScope(s.scope)
		if err != nil {
			return fmt.Errorf("sqlstore setup %q: %w", s.entry.ID, err)
		}
		if !ok {
			continue
		}
		r.ensurePoolSlot(ep)
		setupsByStore[ep.ID] = append(setupsByStore[ep.ID], s)
	}

	r.mu.Lock()
	ids := slices.Sorted(maps.Keys(r.needed))
	r.mu.Unlock()

	for _, id := range ids {
		r.mu.Lock()
		mp := r.pools[id]
		r.mu.Unlock()
		db, err := openEndpoint(ctx, mp.endpoint)
		if err != nil {
			return fmt.Errorf("open sqlstore %q (%s): %w", id, mp.endpoint.Driver, err)
		}
		poolID := id
		if err := resources.Defer("sqlstore-"+poolID, func(context.Context) error {
			mp.ready.CompareAndSwap(db, nil)
			return db.Close()
		}); err != nil {
			return errors.Join(err, db.Close())
		}
		if err := db.PingContext(ctx); err != nil {
			return fmt.Errorf("ping sqlstore %q: %w", id, err)
		}
		for _, s := range setupsByStore[id] {
			var candidate atomic.Pointer[sql.DB]
			candidate.Store(db)
			owner := s.scope.ManifestID
			if owner == "" {
				owner = s.scope.UnitID
			}
			conn := sqlconn.NewScoped(owner, id, mp.endpoint.Driver, candidate.Load)
			err := s.entry.Ensure(ctx, conn)
			candidate.Store(nil)
			if err != nil {
				return fmt.Errorf("sqlstore setup %q on %q: %w", s.entry.ID, id, err)
			}
		}
		mp.ready.Store(db)
	}
	return nil
}

func (r *Registry) Probe(ctx context.Context) error {
	r.mu.Lock()
	ids := slices.Sorted(maps.Keys(r.pools))
	pools := make([]*managedPool, 0, len(ids))
	for _, id := range ids {
		pools = append(pools, r.pools[id])
	}
	r.mu.Unlock()
	var errs []error
	for _, mp := range pools {
		db := mp.ready.Load()
		if db == nil {
			errs = append(errs, fmt.Errorf("sqlstore %q unavailable", mp.endpoint.ID))
			continue
		}
		if err := db.PingContext(ctx); err != nil {
			errs = append(errs, fmt.Errorf("sqlstore %q ping failed: %w", mp.endpoint.ID, err))
		}
	}
	return errors.Join(errs...)
}

func openEndpoint(ctx context.Context, ep storageport.Endpoint) (*sql.DB, error) {
	switch strings.ToLower(strings.TrimSpace(ep.Driver)) {
	case "sqlite":
		path := strings.TrimSpace(ep.Path)
		if path == "" {
			return nil, errors.New("sqlite endpoint requires path")
		}
		if path != ":memory:" && !strings.HasPrefix(path, "file::memory:") {
			if dir := filepath.Dir(path); dir != "" && dir != "." {
				if err := os.MkdirAll(dir, 0o700); err != nil {
					return nil, err
				}
			}
		}
		db, err := sql.Open("sqlite", path)
		if err != nil {
			return nil, err
		}
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		for _, pragma := range []string{
			"PRAGMA journal_mode=WAL;",
			"PRAGMA synchronous=NORMAL;",
			"PRAGMA busy_timeout=5000;",
			"PRAGMA foreign_keys=ON;",
		} {
			if _, err := db.ExecContext(ctx, pragma); err != nil {
				// Best-effort pool cleanup while returning the primary SQLite pragma initialization error.
				_ = db.Close()
				return nil, err
			}
		}
		return db, nil
	case "postgresql", "postgres":
		if strings.TrimSpace(ep.URI) == "" {
			return nil, errors.New("postgresql endpoint requires uri")
		}
		cfg, err := pgx.ParseConfig(ep.URI)
		if err != nil {
			return nil, err
		}
		db := stdlib.OpenDB(*cfg)
		if ep.MaxPoolSize > 0 {
			db.SetMaxOpenConns(int(ep.MaxPoolSize))
		}
		return db, nil
	default:
		return nil, fmt.Errorf("unsupported relational driver %q", ep.Driver)
	}
}
