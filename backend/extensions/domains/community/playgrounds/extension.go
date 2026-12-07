// Package playgrounds binds the community playgrounds domain extension leaf covering
// global-sequence achievement certificates, verifiable comment floor raffles,
// scheduled festival themes, atomic passphrase airdrops, and time capsules.
package playgrounds

import (
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/internal/contributions"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/playgrounds/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type Guard = httpapi.Guard
type AccountDirectory = httpapi.AccountDirectory
type ProfileCards = httpapi.ProfileCards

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
	Clock        clock.Source
	Random       io.Reader
}

type StoreOutputs struct {
	Store api.Store
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	return StoreOutputs{
		Store: &store.PlaygroundsStore{
			DB:     in.Database,
			Tx:     in.Transactions,
			Clock:  in.Clock,
			Random: in.Random,
		},
	}, nil
}

type RouteInputs struct {
	Routes     transport.Routes
	Store      api.Store
	Accounts   AccountDirectory
	Profiles   ProfileCards
	RuntimeCfg runtimecfg.Reader
	HotCache   hotcache.Factory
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
		Profiles:   in.Profiles,
		RuntimeCfg: in.RuntimeCfg,
		HotCache:   in.HotCache,
		Guard:      in.Guard,
		Responder:  in.Responder,
		Audit:      in.Audit,
		Admission:  in.Admission,
		Clock:      in.Clock,
	}.Register(in.Routes)
}

type ExportInputs struct {
	Store   api.Store
	Clock   clock.Source
	Sources content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	return in.Sources.AddExportSource(contributions.NewExportSource(in.Store, in.Clock))
}

type CleanupInputs struct {
	Store api.Store
	Hooks content.CleanupSink
}

func RegisterCleanup(in CleanupInputs) error {
	return in.Hooks.AddCleanupHook(contributions.NewCleanupHook(in.Store))
}
