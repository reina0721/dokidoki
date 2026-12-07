// Package analytics provides the admin site-wide operational BI aggregation and
// D1/D7/D30 cohort retention engine, including passive live counter collectors,
// heavy scheduled rollups, and RBAC-guarded admin BI endpoints.
package analytics

import (
	"errors"
	"log/slog"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/internal/collector"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/internal/policy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/internal/worker"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type Guard = httpapi.Guard
type Collectors = collector.Collectors

func NewCollectors() *Collectors {
	return collector.NewCollectors()
}

type SetupInputs struct {
	Setups docconn.Preparations
}

func RegisterSetup(in SetupInputs) error {
	if in.Setups == nil {
		return errors.New("domains.analytics.setup requires database setup receiver")
	}
	return in.Setups.AddSetup(store.Preparation())
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.analytics.schema requires runtimecfg schema sink")
	}
	return in.Schemas.AddSchema(policy.SchemaSpec())
}

type StoreInputs struct {
	Database docconn.Connection
	HotCache hotcache.Factory
	Clock    clock.Source
}

type StoreOutputs struct {
	Store   api.Store
	Tracker api.Tracker
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	if in.Database == nil {
		return StoreOutputs{}, errors.New("domains.analytics.store requires database connection")
	}
	svc, err := store.NewService(store.Options{
		Backend:  store.NewBackend(in.Database),
		HotCache: in.HotCache,
		Clock:    in.Clock,
	})
	if err != nil {
		return StoreOutputs{}, err
	}
	return StoreOutputs{
		Store:   svc,
		Tracker: svc,
	}, nil
}

type WorkerInputs struct {
	Collectors *Collectors
	Store      api.Store
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
	Logger     *slog.Logger
	Handlers   jobs.HandlerSink
	Schedules  jobs.ScheduleSink
}

type WorkerOutputs struct {
	Rollup api.Rollup
}

func RegisterWorker(in WorkerInputs) (out WorkerOutputs, err error) {
	if in.Store == nil || in.Handlers == nil || in.Schedules == nil {
		return WorkerOutputs{}, errors.New("domains.analytics.worker requires store, handlers, and schedules sinks")
	}
	cols := in.Collectors
	if cols == nil {
		cols = NewCollectors()
	}
	w := &worker.RollupWorker{
		Store:      in.Store,
		Collectors: cols.Seal(),
		RuntimeCfg: in.RuntimeCfg,
		Clock:      in.Clock,
		Logger:     in.Logger,
	}
	if err := in.Handlers.AddHandler(w.HandlerSpec()); err != nil {
		return WorkerOutputs{}, err
	}
	if err := in.Schedules.AddSchedule(worker.ScheduleSpec()); err != nil {
		return WorkerOutputs{}, err
	}
	return WorkerOutputs{Rollup: w}, nil
}

type HTTPInputs struct {
	Store      api.Store
	Rollup     api.Rollup
	Guard      Guard
	Responder  transport.Responder
	RuntimeCfg runtimecfg.Reader
	Audit      audit.Recorder
	Admission  admission.Policy
	Clock      clock.Source
	Routes     transport.Routes
}

func RegisterHTTP(in HTTPInputs) error {
	if in.Store == nil || in.Rollup == nil || in.Guard == nil || in.Responder == nil || in.Routes == nil {
		return errors.New("domains.analytics.http requires store, rollup, guard, responder, and routes")
	}
	return httpapi.Handlers{
		Store:      in.Store,
		Rollup:     in.Rollup,
		Guard:      in.Guard,
		Responder:  in.Responder,
		RuntimeCfg: in.RuntimeCfg,
		Audit:      in.Audit,
		Admission:  in.Admission,
		Clock:      in.Clock,
	}.Register(in.Routes)
}
