// Package pats binds the Personal Access Token (PAT) identity domain extension leaf,
// providing fine-grained scoped API tokens, sessionguard.pat-resolver@1 verification,
// throttled async lastUsedAt tracking, data export, and account cleanup.
package pats

import (
	"errors"
	"io"
	"log/slog"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/pats/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/pats/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/pats/internal/contributions"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/identity/pats/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/pats/internal/resolver"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/pats/internal/store"
)

type Guard = httpapi.Guard
type AccountRestrictions = api.AccountRestrictions
type AccountDirectory = httpapi.AccountDirectory
type GovernanceGuard = httpapi.GovernanceGuard

// PATResolverSink structurally matches the sessionguard.pat-resolver@1 contribution sink.
type PATResolverSink interface {
	AddPATResolver(access.PATResolver) error
}

// PATUseRecorderSink structurally matches the sessionguard.pat-use-recorder@1 contribution sink.
type PATUseRecorderSink interface {
	AddPATUseRecorder(access.PATUseRecorder) error
}

type SetupInputs struct {
	Schemas datastore.SchemaSink
}

func RegisterSetup(in SetupInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.pats.setup requires datastore schema sink")
	}
	return in.Schemas.AddSchema(store.Schema())
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.pats.schema requires runtimecfg schema sink")
	}
	return in.Schemas.AddSchema(config.SchemaSpec())
}

type StoreInputs struct {
	Store  datastore.Store
	Random io.Reader
}

type StoreOutputs struct {
	Store api.Store
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	return StoreOutputs{Store: &store.PATStore{DS: in.Store, Random: in.Random}}, nil
}

type ResolverInputs struct {
	Units           spi.UnitSink
	Store           api.Store
	Restrictions    AccountRestrictions
	RuntimeCfg      runtimecfg.Reader
	Clock           clock.Source
	Logger          *slog.Logger
	PATResolvers    PATResolverSink
	PATUseRecorders PATUseRecorderSink
}

func RegisterResolver(in ResolverInputs) error {
	res, err := resolver.New(resolver.Options{
		Store:        in.Store,
		Restrictions: in.Restrictions,
		RuntimeCfg:   in.RuntimeCfg,
		Clock:        in.Clock,
		Logger:       in.Logger,
	})
	if err != nil {
		return err
	}
	if in.Units != nil {
		if err := in.Units.Add(res.Unit("domains.pats.resolver")); err != nil {
			return err
		}
	}
	if in.PATResolvers != nil {
		if err := in.PATResolvers.AddPATResolver(res.ResolverFunc()); err != nil {
			return err
		}
	}
	if in.PATUseRecorders != nil {
		if err := in.PATUseRecorders.AddPATUseRecorder(res.RecordUseFunc()); err != nil {
			return err
		}
	}
	return nil
}

type RouteInputs struct {
	Routes     transport.Routes
	Store      api.Store
	Accounts   AccountDirectory
	Governance GovernanceGuard
	RuntimeCfg runtimecfg.Reader
	Guard      Guard
	Responder  transport.Responder
	Audit      audit.Recorder
	Admission  admission.Policy
	Clock      clock.Source
	Random     io.Reader
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:      in.Store,
		Accounts:   in.Accounts,
		Governance: in.Governance,
		RuntimeCfg: in.RuntimeCfg,
		Guard:      in.Guard,
		Responder:  in.Responder,
		Audit:      in.Audit,
		Admission:  in.Admission,
		Clock:      in.Clock,
		Random:     in.Random,
	}.Register(in.Routes)
}

type ExportInputs struct {
	Store   api.Store
	Sources content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	if in.Sources == nil {
		return errors.New("domains.pats.export requires export source sink")
	}
	return in.Sources.AddExportSource(contributions.NewExportSource(in.Store))
}

type CleanupInputs struct {
	Store api.Store
	Hooks content.CleanupSink
}

func RegisterCleanup(in CleanupInputs) error {
	if in.Hooks == nil {
		return errors.New("domains.pats.cleanup requires account cleanup sink")
	}
	return in.Hooks.AddCleanupHook(contributions.NewCleanupHook(in.Store))
}

type RevocationInputs struct {
	Store      api.Store
	RuntimeCfg runtimecfg.Reader
	Hooks      access.CredentialRevocationSink
}

func RegisterRevocation(in RevocationInputs) error {
	if in.Hooks == nil {
		return errors.New("domains.pats.revocation requires credential revocation sink")
	}
	return in.Hooks.AddCredentialRevocationHook(contributions.NewRevocationHook(in.Store, in.RuntimeCfg))
}
