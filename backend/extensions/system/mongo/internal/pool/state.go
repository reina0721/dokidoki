// Package pool owns the candidate client, its preparations and the published read-only database handle.
package pool

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/system/mongo/internal/session"
	"github.com/reina0721/dokidoki/backend/extensions/system/mongo/internal/setup"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type Pool struct {
	owner    transaction.Owner
	config   Config
	setups   *setup.Collection
	observer telemetry.Observer
	ready    atomic.Pointer[mongo.Database]
}

func New(cfg Config, setups *setup.Collection) *Pool {
	if cfg.TLS != nil {
		cfg.TLS = cfg.TLS.Clone()
	}
	return &Pool{config: cfg, setups: setups}
}

func NewObserved(cfg Config, setups *setup.Collection, observer telemetry.Observer) *Pool {
	p := New(cfg, setups)
	p.observer = observer
	return p
}

func (p *Pool) Database() *mongo.Database { return p.ready.Load() }

func (p *Pool) InitBudget() (time.Duration, error) { return p.config.initBudget() }

func (p *Pool) Within(ctx context.Context, fn func(context.Context) error) error {
	view, err := p.View(ctx)
	if err != nil {
		return err
	}
	if fn == nil {
		return errors.New("missing transaction callback")
	}
	operation := func(tx context.Context) error {
		// Nested callers must observe the same context and native session.
		marked, err := p.owner.View(tx)
		if err != nil {
			return err
		}
		if marked == transaction.Active {
			return fn(tx)
		}
		joined, end, err := p.owner.Enter(tx, transaction.Active)
		if err != nil {
			return err
		}
		defer end()
		return fn(joined)
	}
	if p.observer == nil || view == transaction.Active {
		return session.Within(ctx, p.Database(), operation)
	}
	traced, end := p.observer.Start(ctx, "storage.transaction")
	err = session.Within(traced, p.Database(), operation)
	if err != nil && ctx.Err() != nil {
		end(ctx.Err())
	} else if err != nil {
		end(errObservedTransaction)
	} else {
		end(nil)
	}
	return err
}

var errObservedTransaction = errors.New("transaction failed")

func (p *Pool) sourceContext(ctx context.Context, name string) context.Context {
	if p.observer == nil {
		return ctx
	}
	info, _ := operation.From(ctx)
	info.Owner, info.Name = "system.mongo.pool", name
	return operation.With(ctx, info)
}

func (p *Pool) Probe(ctx context.Context) error {
	return CheckPrimary(ctx, p.Database())
}

func CheckPrimary(ctx context.Context, db *mongo.Database) error {
	if db == nil {
		return session.ErrUnavailable
	}
	info, _ := operation.From(ctx)
	info.Owner, info.Name = "system.mongo.pool", "probe"
	return db.Client().Ping(operation.With(ctx, info), readpref.Primary())
}

func (p *Pool) Init(ctx context.Context, resources host.ResourceScope, _ host.TaskScope) (err error) {
	budget, err := p.InitBudget()
	if err != nil {
		return err
	}
	entries := p.setups.Freeze()
	startup, cancel := context.WithTimeout(p.sourceContext(ctx, "startup"), budget)
	defer cancel()
	client, err := mongo.Connect(p.options())
	if err != nil {
		return p.config.endpointError()
	}
	transferred := false
	defer func() {
		if !transferred {
			err = errors.Join(err, disconnect(context.WithoutCancel(ctx), client))
		}
	}()
	db := client.Database(p.config.Name)
	if err := resources.Defer("client", func(stop context.Context) error {
		p.ready.CompareAndSwap(db, nil)
		return disconnect(stop, client)
	}); err != nil {
		return err
	}
	transferred = true
	if err := client.Ping(startup, readpref.Primary()); err != nil {
		return errors.New("MongoDB primary is unavailable or authentication failed")
	}
	if err := setup.Run(startup, db, entries); err != nil {
		return err
	}
	p.ready.Store(db)
	return nil
}
