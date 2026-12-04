// Package pool owns file resources, schema preparation, and native SQL runners.
package pool

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/system/sqlite/api"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	_ "modernc.org/sqlite"
)

type Settings struct{ Path, Mode string }
type Pool struct {
	observer          telemetry.Observer
	settings          Settings
	setups            *Setups
	owner             transaction.Owner
	ready             atomic.Pointer[connection]
	readOnlyRequested atomic.Bool
}

type connection struct {
	*sql.DB
	lifetime context.Context
	readOnly bool
}

func New(cfg Settings, setups *Setups, observer telemetry.Observer) (*Pool, error) {
	if strings.TrimSpace(cfg.Path) == "" || cfg.Path == ":memory:" || strings.HasPrefix(cfg.Path, "file:") {
		return nil, errors.New("a SQLite file path is required")
	}
	if cfg.Mode == "" {
		cfg.Mode = "writer"
	}
	if cfg.Mode != "writer" && cfg.Mode != "reader" {
		return nil, errors.New("invalid SQLite access mode")
	}
	if setups == nil {
		return nil, errors.New("missing SQLite schema preparations")
	}
	return &Pool{settings: cfg, setups: setups, observer: observer}, nil
}

// RestrictToReader is a one-way assembly input. Init snapshots it before any
// file is created, opened, or migrated.
func (p *Pool) RestrictToReader() { p.readOnlyRequested.Store(true) }

func (p *Pool) connect(writable bool) (*sql.DB, error) {
	path, err := filepath.Abs(p.settings.Path)
	if err != nil {
		return nil, err
	}
	// Give a newly created file owner-only permissions, independently of umask.
	// SQLite owns the WAL and SHM permissions relative to the main file.
	mode := "ro"
	pragmas := []string{"busy_timeout(3000)", "foreign_keys(ON)"}
	if writable {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		if file != nil {
			if err := file.Close(); err != nil {
				return nil, err
			}
		}
		mode = "rw"
		pragmas = append(pragmas, "journal_mode(WAL)", "synchronous(FULL)")
	} else {
		pragmas = append(pragmas, "query_only(ON)")
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	if !strings.HasPrefix(u.Path, "/") {
		u.Path = "/" + u.Path
	}
	q := url.Values{"mode": {mode}, "_pragma": pragmas}
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(4)
	return db, nil
}

func (p *Pool) Init(ctx context.Context, resources host.ResourceScope, _ host.TaskScope) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	writable := p.settings.Mode == "writer" && !p.readOnlyRequested.Load()
	db, err := p.connect(writable)
	if err != nil {
		return err
	}
	lifetime, stop := context.WithCancel(context.Background())
	conn := &connection{DB: db, lifetime: lifetime, readOnly: !writable}
	if err := resources.Defer("SQLite file", func(context.Context) error {
		p.ready.CompareAndSwap(conn, nil)
		stop()
		return db.Close()
	}); err != nil {
		stop()
		return errors.Join(err, db.Close())
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := prepare(ctx, db, p.setups.freeze(), writable); err != nil {
		return err
	}
	if err := readable(ctx, db); err != nil {
		return err
	}
	if writable {
		if err := writeProbe(ctx, db); err != nil {
			return err
		}
	}
	p.ready.Store(conn)
	return nil
}

func readable(ctx context.Context, db *sql.DB) error {
	var n int
	// Both tables must be readable even when the caller selected zero leaf migrations.
	return db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM dokidoki_schema) + (SELECT count(*) FROM dokidoki_write_probe)`).Scan(&n)
}

func writeProbe(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `INSERT INTO dokidoki_write_probe(probe) VALUES(1)`); err != nil {
		return err
	}
	return tx.Rollback()
}

var errUnavailable = errors.New("SQLite storage has not been published")

func (p *Pool) Writable(ctx context.Context) error {
	db := p.ready.Load()
	if db == nil {
		return errUnavailable
	}
	if db.readOnly {
		return errors.New("SQLite host has read-only access")
	}
	if err := readable(ctx, db.DB); err != nil {
		return err
	}
	return writeProbe(ctx, db.DB)
}

func (p *Pool) Runner(ctx context.Context) (api.Runner, error) {
	v, err := p.View(ctx)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	db := p.ready.Load()
	if db == nil {
		return nil, errUnavailable
	}
	if v == transaction.Active {
		tx, ok := ctx.Value(sqlTxKey{}).(*sql.Tx)
		if !ok || tx == nil {
			return nil, fmt.Errorf("missing SQL transaction: %w", transaction.ErrNotJoined)
		}
		return tx, nil
	}
	return db.DB, nil
}
