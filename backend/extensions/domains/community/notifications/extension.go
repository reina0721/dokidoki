// Package notifications binds the omnichannel notifications inbox, interaction folding
// aggregator, subscription fanout workers, realtime/Web Push/mobile push dispatch,
// multi-language timezone email digests, and Type x Channel + DND preference matrix.
package notifications

import (
	"errors"
	"io"
	"log/slog"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/push"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/internal/contributions"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/internal/engine"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/internal/mailcopy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/internal/worker"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type Guard = httpapi.Guard
type ProfileCards = httpapi.ProfileCards
type ProfilePreferences = engine.ProfilePreferences
type BlockingRelations = engine.BlockingRelations
type InteractionPrivacy = engine.InteractionPrivacyReader
type Following = engine.Following
type MutualChecker = engine.MutualChecker
type SpecialFollowers = engine.SpecialFollowers
type AccountDirectory = engine.AccountDirectory
type MailDelivery = engine.MailDelivery

type SetupInputs struct {
	Setups docconn.Preparations
}

func RegisterSetup(in SetupInputs) error {
	if in.Setups == nil {
		return errors.New("domains.notifications.setup requires database setup receiver")
	}
	return in.Setups.AddSetup(store.Preparation())
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.notifications.schema requires runtimecfg schema sink")
	}
	return in.Schemas.AddSchema(config.SchemaSpec())
}

type StoreInputs struct {
	Database     docconn.Connection
	Transactions transaction.Transactor
	Clock        clock.Source
	Random       io.Reader
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	return &store.NotificationStore{
		DB:     in.Database,
		Tx:     in.Transactions,
		Clock:  in.Clock,
		Random: in.Random,
	}, nil
}

type EngineInputs struct {
	Units            spi.UnitSink
	Store            api.Store
	RuntimeCfg       runtimecfg.Reader
	Blocking         BlockingRelations
	Privacy          InteractionPrivacy
	Preferences      ProfilePreferences
	Following        Following
	Mutual           MutualChecker
	SpecialFollowers SpecialFollowers
	Accounts         AccountDirectory
	Realtime         realtime.Publisher
	Push             push.Sender
	Mailer           MailDelivery
	Jobs             jobs.Enqueuer
	Clock            clock.Source
	Logger           *slog.Logger
}

type EngineOutputs struct {
	Inbox      api.Inbox
	Dispatcher api.Dispatcher
}

func BindEngine(in EngineInputs) (result EngineOutputs, err error) {
	eng := engine.New(engine.Options{
		Store:            in.Store,
		RuntimeCfg:       in.RuntimeCfg,
		Blocking:         in.Blocking,
		Privacy:          in.Privacy,
		Preferences:      in.Preferences,
		Following:        in.Following,
		Mutual:           in.Mutual,
		SpecialFollowers: in.SpecialFollowers,
		Accounts:         in.Accounts,
		Realtime:         in.Realtime,
		Push:             in.Push,
		Mailer:           in.Mailer,
		DigestRenderer:   mailcopy.Renderer{},
		Jobs:             in.Jobs,
		Clock:            in.Clock,
		Logger:           in.Logger,
		AsyncBufferSize:  config.DefaultAsyncBufferSize,
	})
	if in.Units != nil {
		if err := in.Units.Add(eng.Unit("domains.notifications.engine")); err != nil {
			return EngineOutputs{}, err
		}
	}
	return EngineOutputs{
		Inbox:      eng,
		Dispatcher: eng,
	}, nil
}

type WorkerInputs struct {
	Dispatcher api.Dispatcher
	Handlers   jobs.HandlerSink
}

func RegisterWorker(in WorkerInputs) error {
	if in.Handlers == nil {
		return errors.New("domains.notifications.worker requires job handler sink")
	}
	return in.Handlers.AddHandler(worker.FanoutHandler(in.Dispatcher))
}

type DigestWorkerInputs struct {
	Dispatcher api.Dispatcher
	Handlers   jobs.HandlerSink
	Schedules  jobs.ScheduleSink
}

func RegisterDigestWorker(in DigestWorkerInputs) error {
	if in.Handlers == nil || in.Schedules == nil {
		return errors.New("domains.notifications.digest-worker requires heavy handler and schedule sinks")
	}
	if err := in.Handlers.AddHandler(worker.DigestHandler(in.Dispatcher)); err != nil {
		return err
	}
	return in.Schedules.AddSchedule(worker.DigestSchedule())
}

type RouteInputs struct {
	Routes      transport.Routes
	Store       api.Store
	Dispatcher  api.Dispatcher
	Guard       Guard
	Responder   transport.Responder
	Profiles    ProfileCards
	Preferences ProfilePreferences
	Accounts    AccountDirectory
	Push        push.Sender
	Audit       audit.Recorder
	Admission   admission.Policy
	Clock       clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:       in.Store,
		Dispatcher:  in.Dispatcher,
		Guard:       in.Guard,
		Responder:   in.Responder,
		Profiles:    in.Profiles,
		Preferences: in.Preferences,
		Accounts:    in.Accounts,
		Push:        in.Push,
		Audit:       in.Audit,
		Admission:   in.Admission,
		Clock:       in.Clock,
	}.Register(in.Routes)
}

type ExportInputs struct {
	Store   api.Store
	Sources content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	if in.Sources == nil {
		return errors.New("domains.notifications.export requires export sink")
	}
	return in.Sources.AddExportSource(contributions.NewExportSource(in.Store))
}

type CleanupInputs struct {
	Store api.Store
	Hooks content.CleanupSink
}

func RegisterCleanup(in CleanupInputs) error {
	if in.Hooks == nil {
		return errors.New("domains.notifications.cleanup requires cleanup sink")
	}
	return in.Hooks.AddCleanupHook(contributions.NewCleanupHook(in.Store))
}
