// Package pool owns the candidate client, its preparations and the published read-only database handle.
package pool

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/system/mongo/internal/session"
	"github.com/reina0721/dokidoki/backend/extensions/system/mongo/internal/setup"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type Pool struct {
	config Config
	setups *setup.Collection
	ready  atomic.Pointer[mongo.Database]
}

func New(cfg Config, setups *setup.Collection) *Pool {
	if cfg.TLS != nil {
		cfg.TLS = cfg.TLS.Clone()
	}
	return &Pool{config: cfg, setups: setups}
}

func (p *Pool) Database() *mongo.Database { return p.ready.Load() }

func (p *Pool) InitBudget() time.Duration { return 3 * p.config.Timeout }

func (p *Pool) Within(ctx context.Context, fn func(context.Context) error) error {
	return session.Within(ctx, p.Database(), fn)
}

func (p *Pool) Probe(ctx context.Context) error {
	db := p.Database()
	if db == nil {
		return session.ErrUnavailable
	}
	return db.Client().Ping(ctx, readpref.Primary())
}

func (p *Pool) Init(ctx context.Context, resources host.ResourceScope, _ host.TaskScope) (err error) {
	entries := p.setups.Freeze()
	startup, cancel := context.WithTimeout(ctx, p.InitBudget())
	defer cancel()
	client, err := mongo.Connect(clientOptions(p.config))
	if err != nil {
		return errors.New("MongoDB client configuration is invalid")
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
