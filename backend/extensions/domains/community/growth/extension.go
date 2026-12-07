// Package growth binds the community growth and creator incentive domain extension
// leaf covering LV0-LV6 EXP leveling and permission gating, membership/partition
// quiz engine, daily check-in/streak/retroactive cards and task center, unified
// non-cash double-entry virtual coin ledger, creator fanclubs and site-wide fan
// medal hydration, and offline personal annual community footprint snapshots.
package growth

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/contributions"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/growth/internal/worker"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type Guard = httpapi.Guard
type AccountDirectory = store.AccountDirectory
type HTTPAccountDirectory = httpapi.AccountDirectory

type LevelGuardSink interface {
	AddLevelGuard(access.LevelGuard) error
}

type SetupInputs struct {
	Setups docconn.Preparations
}

func RegisterSetup(in SetupInputs) error {
	return in.Setups.AddSetup(store.Preparation())
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	return in.Schemas.AddSchema(config.SchemaSpec())
}

type StoreInputs struct {
	Database     docconn.Connection
	Transactions transaction.Transactor
	Accounts     AccountDirectory
	RuntimeCfg   runtimecfg.Reader
	HotCache     hotcache.Factory
	Clock        clock.Source
}

type StoreOutputs struct {
	Store     api.Store
	Exp       api.ExpAwarder
	Coins     api.CoinLedger
	FanMedals api.FanMedalHydrator
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	st, err := store.New(in.Database, in.Transactions, store.Dependencies{
		Accounts:   in.Accounts,
		RuntimeCfg: in.RuntimeCfg,
		HotCache:   in.HotCache,
		Clock:      in.Clock,
	})
	if err != nil {
		return StoreOutputs{}, err
	}
	return StoreOutputs{
		Store:     st,
		Exp:       st,
		Coins:     st,
		FanMedals: st,
	}, nil
}

type LevelGuardInputs struct {
	Store       api.Store
	RuntimeCfg  runtimecfg.Reader
	LevelGuards LevelGuardSink
}

func RegisterLevelGuard(in LevelGuardInputs) error {
	return in.LevelGuards.AddLevelGuard(contributions.NewLevelGuard(in.Store, in.RuntimeCfg))
}

type RouteInputs struct {
	Routes     transport.Routes
	Store      api.Store
	Accounts   HTTPAccountDirectory
	RuntimeCfg runtimecfg.Reader
	Jobs       jobs.Enqueuer
	Guard      Guard
	Responder  transport.Responder
	Audit      audit.Recorder
	Admission  admission.Policy
	Clock      clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:      in.Store,
		Accounts:   in.Accounts,
		RuntimeCfg: in.RuntimeCfg,
		Jobs:       in.Jobs,
		Guard:      in.Guard,
		Responder:  in.Responder,
		Audit:      in.Audit,
		Admission:  in.Admission,
		Clock:      in.Clock,
	}.Register(in.Routes)
}

type AnnualWorkerInputs struct {
	Store    api.Store
	Clock    clock.Source
	Handlers jobs.HandlerSink
}

func RegisterAnnualWorker(in AnnualWorkerInputs) error {
	runner := worker.AnnualReportRunner{
		Store: in.Store,
		Clock: in.Clock,
	}
	return in.Handlers.AddHandler(runner.HandlerSpec())
}

type ExportInputs struct {
	Store   api.Store
	Sources content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	return in.Sources.AddExportSource(contributions.NewExportSource(in.Store))
}

type CleanupInputs struct {
	Store api.Store
	Hooks content.CleanupSink
}

func RegisterCleanup(in CleanupInputs) error {
	return in.Hooks.AddCleanupHook(contributions.NewCleanupHook(in.Store))
}
