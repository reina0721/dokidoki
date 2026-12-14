// Package runtimeconfig exposes the Console HTTP management facade for dynamic
// configuration namespaces, dynamic storage infrastructure orchestration, cluster
// reload, feature flags, and lock-free security header policy loading.
package runtimeconfig

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/runtimeconfig/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/site/runtimeconfig/internal/http"
)

type Guard = httpapi.Guard
type SetupState = httpapi.SetupState

type HTTPInputs struct {
	Routes     transport.Routes
	Admin      runtimecfg.AdminStore
	Topology   storageport.Router
	Manager    storageport.Manager
	Governance storageport.GovernanceManager
	SetupState SetupState
	Guard      Guard
	Responder  transport.Responder
	Audit      audit.Recorder
	Admission  admission.Policy
	Clock      clock.Source
}

func RegisterHTTP(in HTTPInputs) error {
	if in.Routes == nil || in.Admin == nil || in.Guard == nil || in.Responder == nil {
		return errors.New("domains.runtimeconfig.http requires routes, admin store, guard, and responder")
	}
	return httpapi.Handlers{
		Admin:      in.Admin,
		Topology:   in.Topology,
		Manager:    in.Manager,
		Governance: in.Governance,
		SetupState: in.SetupState,
		Guard:      in.Guard,
		Responder:  in.Responder,
		Audit:      in.Audit,
		Admission:  in.Admission,
		Clock:      in.Clock,
	}.Register(in.Routes)
}

type SecurityHeaderValues = struct {
	ContentTypeOptions string
	FrameOptions       string
	ReferrerPolicy     string
	HSTS               string
	PermissionsPolicy  string
}

type SecurityHeaderProvider = func(ctx context.Context) SecurityHeaderValues

type SecurityHeaderSink interface {
	AddSecurityHeaderProvider(SecurityHeaderProvider) error
}

type SecurityHeadersInputs struct {
	Reader  runtimecfg.Reader
	Schemas runtimecfg.SchemaSink
	Out     SecurityHeaderSink
}

func RegisterSecurityHeaders(in SecurityHeadersInputs) error {
	if in.Out == nil {
		return errors.New("domains.runtimeconfig.security-headers requires security header sink")
	}
	if in.Schemas != nil {
		if err := in.Schemas.AddSchema(api.DefaultSecurityHeadersSchema()); err != nil {
			return err
		}
	}
	readPolicy := api.NewSecurityHeadersReader(in.Reader)
	return in.Out.AddSecurityHeaderProvider(func(ctx context.Context) SecurityHeaderValues {
		cfg := readPolicy(ctx)
		if !cfg.Enabled {
			return SecurityHeaderValues{
				ContentTypeOptions: "off",
				FrameOptions:       "off",
				ReferrerPolicy:     "off",
				HSTS:               "off",
				PermissionsPolicy:  "off",
			}
		}
		return SecurityHeaderValues{
			FrameOptions:      cfg.FrameOptions,
			ReferrerPolicy:    cfg.ReferrerPolicy,
			HSTS:              cfg.HSTS,
			PermissionsPolicy: cfg.PermissionsPolicy,
		}
	})
}
