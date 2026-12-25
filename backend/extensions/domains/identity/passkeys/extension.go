// Package passkeys binds the WebAuthn / Passkey (FIDO2) identity domain extension leaf,
// providing FIDO2 credential registration, credential management, discoverable and
// identifier-scoped passwordless login, data export, account cleanup, and index inspection.
package passkeys

import (
	"context"
	"errors"
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	maintport "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/internal/contributions"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/passkeys/internal/store"
)

type Guard = httpapi.Guard
type CookiePolicy = httpapi.CookiePolicy
type StaticSettings = config.StaticSettings
type SessionIssuer = api.SessionIssuer
type AccountDirectory = api.AccountDirectory
type GovernanceGuard = httpapi.GovernanceGuard

func LoadStaticSettings(ctx context.Context, section configport.Section) (StaticSettings, error) {
	return config.LoadStatic(ctx, section)
}

type SetupInputs struct {
	Schemas datastore.SchemaSink
}

func RegisterSetup(in SetupInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.passkeys.setup requires datastore schema sink")
	}
	return in.Schemas.AddSchema(store.Schema())
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.passkeys.schema requires runtimecfg schema sink")
	}
	return in.Schemas.AddSchema(config.SchemaSpec())
}

type StoreInputs struct {
	Store  datastore.Store
	Clock  clock.Source
	Random io.Reader
}

type StoreOutputs struct {
	Store api.Store
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	return StoreOutputs{
		Store: store.NewPasskeyStore(in.Store, in.Clock, in.Random),
	}, nil
}

type RouteInputs struct {
	Settings      StaticSettings
	Routes        transport.Routes
	Store         api.Store
	SessionIssuer SessionIssuer
	Accounts      AccountDirectory
	RuntimeCfg    runtimecfg.Reader
	Guard         Guard
	Cookies       CookiePolicy
	Responder     transport.Responder
	PeerExtractor geoip.PeerExtractor
	GeoIP         geoip.Lookup
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
	Governance    GovernanceGuard
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Static:        in.Settings,
		Store:         in.Store,
		SessionIssuer: in.SessionIssuer,
		Accounts:      in.Accounts,
		RuntimeCfg:    in.RuntimeCfg,
		Guard:         in.Guard,
		Cookies:       in.Cookies,
		Responder:     in.Responder,
		PeerExtractor: in.PeerExtractor,
		GeoIP:         in.GeoIP,
		Audit:         in.Audit,
		Admission:     in.Admission,
		Clock:         in.Clock,
		Governance:    in.Governance,
	}.Register(in.Routes)
}

type ExportInputs struct {
	Store   api.Store
	Sources content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	if in.Sources == nil {
		return errors.New("domains.passkeys.export requires export source sink")
	}
	return in.Sources.AddExportSource(contributions.NewExportSource(in.Store))
}

type CleanupInputs struct {
	Store api.Store
	Hooks content.CleanupSink
}

func RegisterCleanup(in CleanupInputs) error {
	if in.Hooks == nil {
		return errors.New("domains.passkeys.cleanup requires account cleanup sink")
	}
	return in.Hooks.AddCleanupHook(contributions.NewCleanupHook(in.Store))
}

type InspectionInputs struct {
	Store datastore.Store
	Out   maintport.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	if in.Out == nil {
		return errors.New("domains.passkeys.index-inspections requires maintenance inspection sink")
	}
	return in.Out.AddInspection(maintenance.Inspection(in.Store))
}
