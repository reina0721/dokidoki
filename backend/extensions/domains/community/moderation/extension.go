// Package moderation binds the site-wide tiered sensitive words, priority
// moderation queue with atomic lease locking & QA sampling, full-scenario
// user reports, fine-grained capability guards, credit score & appeals,
// crowdsourced Discipline Jury, and Community Notes bridging consensus leaf.
package moderation

import (
	"errors"
	"io"
	"log/slog"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/internal/contributions"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/internal/engine"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/internal/registry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type Guard = httpapi.Guard
type AccountDirectory = engine.AccountDirectory
type NotificationInbox = engine.NotificationInbox
type Targets = registry.Targets

// CapabilityGuardSink structurally matches sessionguard.capability-guard@1.
type CapabilityGuardSink interface {
	AddCapabilityGuard(access.CapabilityGuard) error
}

// NewTargets constructs the passive contribution receiver for moderation.targets@1.
func NewTargets() *Targets {
	return registry.NewTargets()
}

type SetupInputs struct {
	Setups docconn.Preparations
}

func RegisterSetup(in SetupInputs) error {
	if in.Setups == nil {
		return errors.New("domains.moderation.setup requires database setup receiver")
	}
	return in.Setups.AddSetup(store.Preparation())
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.moderation.schema requires runtimecfg schema sink")
	}
	return in.Schemas.AddSchema(config.SchemaSpec())
}

type StoreInputs struct {
	Database     docconn.Connection
	Transactions transaction.Transactor
	Clock        clock.Source
	Random       io.Reader
	HotCache     hotcache.Factory
}

type StoreOutputs struct {
	Store    api.Store
	Demotion api.DemotionChecker
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	st := &store.ModerationStore{
		DB:     in.Database,
		Tx:     in.Transactions,
		Clock:  in.Clock,
		Random: in.Random,
	}
	if err := st.InitCache(in.HotCache); err != nil {
		return StoreOutputs{}, err
	}
	return StoreOutputs{
		Store:    st,
		Demotion: st,
	}, nil
}

type CapabilityGuardInputs struct {
	Store  api.Store
	Clock  clock.Source
	Guards CapabilityGuardSink
}

func RegisterCapabilityGuard(in CapabilityGuardInputs) error {
	if in.Guards == nil {
		return errors.New("domains.moderation.capability-guard requires capability guard sink")
	}
	return in.Guards.AddCapabilityGuard(engine.EvaluateCapabilityGuard(in.Store, in.Clock))
}

type EngineInputs struct {
	Units         spi.UnitSink
	Targets       *Targets
	Store         api.Store
	Reloader      contentfilter.Reloader
	Checker       contentfilter.Checker
	Broker        realtime.Broker
	Notifications NotificationInbox
	RuntimeCfg    runtimecfg.Reader
	Accounts      AccountDirectory
	Audit         audit.Recorder
	Clock         clock.Source
	Random        io.Reader
	Logger        *slog.Logger
}

func BindEngine(in EngineInputs) (result api.Engine, err error) {
	targets := in.Targets
	if targets == nil {
		targets = NewTargets()
	}
	svc := engine.New(engine.Options{
		Store:         in.Store,
		Targets:       targets.Seal(),
		Reloader:      in.Reloader,
		Checker:       in.Checker,
		Broker:        in.Broker,
		Notifications: in.Notifications,
		RuntimeCfg:    in.RuntimeCfg,
		Accounts:      in.Accounts,
		Audit:         in.Audit,
		Clock:         in.Clock,
		Random:        in.Random,
		Logger:        in.Logger,
	})
	if in.Units != nil {
		if err := in.Units.Add(svc.Unit("domains.moderation.engine")); err != nil {
			return nil, err
		}
	}
	return svc, nil
}

type RouteInputs struct {
	Routes    transport.Routes
	Engine    api.Engine
	Accounts  AccountDirectory
	Guard     Guard
	Responder transport.Responder
	Admission admission.Policy
	Clock     clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Engine:    in.Engine,
		Accounts:  in.Accounts,
		Guard:     in.Guard,
		Responder: in.Responder,
		Admission: in.Admission,
		Clock:     in.Clock,
	}.Register(in.Routes)
}

type ExportInputs struct {
	Store   api.Store
	Sources content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	if in.Sources == nil {
		return errors.New("domains.moderation.export requires export sink")
	}
	return in.Sources.AddExportSource(contributions.NewExportSource(in.Store))
}

type CleanupInputs struct {
	Store api.Store
	Hooks content.CleanupSink
}

func RegisterCleanup(in CleanupInputs) error {
	if in.Hooks == nil {
		return errors.New("domains.moderation.cleanup requires cleanup sink")
	}
	return in.Hooks.AddCleanupHook(contributions.NewCleanupHook(in.Store))
}
