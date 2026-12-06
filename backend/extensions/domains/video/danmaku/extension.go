package danmaku

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/policy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/worker"
)

type RouteInputs struct {
	Routes      transport.Routes
	Store       api.Store
	Guard       httpapi.Guard
	Responder   transport.Responder
	Admission   admission.Policy
	Audit       audit.Recorder
	Clock       clock.Source
	RuntimeCfg  runtimecfg.Reader
	Enqueuer    jobs.Enqueuer
	Realtime    realtime.Publisher
	Filter      contentfilter.Checker
	Permissions httpapi.PermissionChecker
	Accounts    httpapi.AccountDirectory
}

func RegisterStoreHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:       in.Store,
		Guard:       in.Guard,
		Responder:   in.Responder,
		Admission:   in.Admission,
		Audit:       in.Audit,
		Clock:       in.Clock,
		RuntimeCfg:  in.RuntimeCfg,
		Enqueuer:    in.Enqueuer,
		Realtime:    in.Realtime,
		Filter:      in.Filter,
		Permissions: in.Permissions,
		Accounts:    in.Accounts,
	}.Register(in.Routes)
}

type WorkerInputs struct {
	Store    api.Store
	Clock    clock.Source
	Handlers jobs.HandlerSink
}

func RegisterWorker(in WorkerInputs) error {
	if in.Store == nil || in.Handlers == nil {
		return errors.New("domains.danmaku.worker requires store and job handler sink")
	}
	return in.Handlers.AddHandler(worker.MaskHandler(in.Store, in.Clock))
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.danmaku.schema requires runtimecfg schema sink")
	}
	return in.Schemas.AddSchema(policy.SchemaSpec())
}
