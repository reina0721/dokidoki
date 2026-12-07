// Package vanity binds the vanity UID vault, hot-reloadable O(1) allocator skip rules,
// claim vouchers, and personal /@handle short-links domain extension leaf.
//
// It intentionally splits allocator-policy (requiring only database.connection) from
// HTTP handlers (consuming accounts.directory and accounts.vanity-uid) so the static
// assembly graph stays strictly acyclic:
//
//	domains.vanity.allocator-policy -> domains.accounts.store -> domains.vanity.http
package vanity

import (
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/internal/contributions"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type Guard = httpapi.Guard
type AccountDirectory = httpapi.AccountDirectory
type VanityUIDSwapper = httpapi.VanityUIDSwapper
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

// AllocatorPolicyInputs defines the minimal acyclic dependencies for domains.vanity.allocator-policy.
type AllocatorPolicyInputs struct {
	Database docconn.Connection
	Clock    clock.Source
	Units    spi.UnitSink
}

// AllocatorPolicyOutputs exposes the lock-free O(1) IDPolicy and hot-reloader handle.
type AllocatorPolicyOutputs struct {
	IDPolicy api.IDPolicy
	Reloader api.PolicyReloader
}

func BindAllocatorPolicy(in AllocatorPolicyInputs) (out AllocatorPolicyOutputs, err error) {
	svc := store.NewPolicyService(in.Database, in.Clock)
	if in.Units != nil {
		if err := in.Units.Add(svc.Unit("domains.vanity.allocator-policy")); err != nil {
			return AllocatorPolicyOutputs{}, err
		}
	}
	return AllocatorPolicyOutputs{
		IDPolicy: svc.IDPolicy(),
		Reloader: svc,
	}, nil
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
		Store: &store.VanityStore{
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
	Reloader   api.PolicyReloader
	Accounts   AccountDirectory
	VanityUID  VanityUIDSwapper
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
		Reloader:   in.Reloader,
		Accounts:   in.Accounts,
		VanityUID:  in.VanityUID,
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
