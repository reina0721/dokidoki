// Package sqlite registers the file-backed SQL host selected by SQLite releases.
package sqlite

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/sqlite/api"
	"github.com/reina0721/dokidoki/backend/extensions/system/sqlite/internal/pool"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Settings = pool.Settings
type Setups struct{ items pool.Setups }

func NewSetups() *Setups                         { return &Setups{} }
func (s *Setups) AddSetup(item api.Setup) error  { return s.items.AddSetup(item) }
func (s *Setups) Identity(item api.Setup) string { return item.ID }

func Load(ctx context.Context, section config.Section) (Settings, error) {
	path, _ := section.Lookup("SQLITE_PATH")
	if strings.TrimSpace(path) == "" || path == ":memory:" || strings.HasPrefix(path, "file:") {
		return Settings{}, &config.FieldError{Field: "SQLITE_PATH"}
	}
	mode, present := section.Lookup("SQLITE_MODE")
	if !present {
		mode = "writer"
	}
	if mode != "writer" && mode != "reader" {
		return Settings{}, &config.FieldError{Field: "SQLITE_MODE"}
	}
	return Settings{Path: path, Mode: mode}, ctx.Err()
}

type Inputs struct {
	Observer telemetry.Observer
	Units    spi.UnitSink
	Settings Settings
	Setups   *Setups
}

type Outputs struct {
	Database         api.Database
	Transactor       transaction.Transactor
	Boundary         transaction.Boundary
	Writable         func(context.Context) error
	RestrictToReader func()
}

func Bind(in Inputs) (result Outputs, err error) {
	if in.Units == nil || in.Setups == nil {
		return Outputs{}, errors.New("missing SQLite host bindings")
	}
	p, err := pool.New(in.Settings, &in.Setups.items, in.Observer)
	if err != nil {
		return Outputs{}, err
	}
	if err := in.Units.Add(host.Unit{ID: "system.sqlite.pool", InitBudget: 30 * time.Second, Init: p.Init}); err != nil {
		return Outputs{}, err
	}
	return Outputs{Database: p, Transactor: p, Boundary: p, Writable: p.Writable, RestrictToReader: p.RestrictToReader}, nil
}
