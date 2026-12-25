package compliance

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realname"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/compliance/api"
	endpoint "github.com/reina0721/dokidoki/backend/extensions/domains/identity/compliance/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/compliance/internal/service"
)

type Settings = service.Settings
type Guard = endpoint.Guard
type AccountDirectory = endpoint.AccountDirectory
type GovernanceGuard = endpoint.GovernanceGuard

func LoadSettings(_ context.Context, section configport.Section) (Settings, error) {
	var out Settings
	if section != nil {
		if pepper, ok := section.Lookup("COMPLIANCE_HASH_PEPPER"); ok {
			out.HashPepper = strings.TrimSpace(pepper)
		}
	}
	return out, nil
}

type HTTPInputs struct {
	Settings   Settings
	Store      api.Store
	Accounts   AccountDirectory
	Governance GovernanceGuard
	Realname   realname.Provider
	Decisions  Guard
	Responder  transport.Responder
	Admission  admission.Policy
	Audit      audit.Recorder
	Clock      clock.Source
	Routes     transport.Routes
}

func BindHTTP(in HTTPInputs) error {
	svc := service.Service{
		Store:     in.Store,
		Realname:  in.Realname,
		Admission: in.Admission,
		Audit:     in.Audit,
		Clock:     in.Clock,
		Settings:  in.Settings,
	}
	return endpoint.RegisterWithAdmin(in.Routes, svc, in.Decisions, in.Responder, in.Accounts, in.Governance)
}

type ExportInputs struct {
	Store   api.Store
	Sources content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	return in.Sources.AddExportSource(content.ExportSource{
		ID:       "compliance",
		Filename: "compliance-status.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			return service.ExportAccountData(ctx, in.Store, accountID)
		},
	})
}

type CleanupInputs struct {
	Store api.Store
	Hooks content.CleanupSink
}

func RegisterCleanup(in CleanupInputs) error {
	return in.Hooks.AddCleanupHook(content.CleanupHook{
		ID: "compliance",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			return in.Store.DeleteAccountCompliance(ctx, accountID)
		},
	})
}
