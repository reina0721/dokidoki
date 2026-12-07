// Package riskcontrol binds the adaptive risk-triggered human-verification captcha guard
// and async anti-fraud / bot-farm detection and counter rollback domain extension leaf.
package riskcontrol

import (
	"errors"
	"io"
	"log/slog"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	captchacontract "github.com/reina0721/dokidoki/backend/contracts/infra/captcha"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/antifraud"
	captchaguard "github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/captcha"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/config"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/registry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/worker"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type Guard = httpapi.Guard
type RollbackHooks = registry.RollbackHooks

// CaptchaGuardSink structurally matches the sessionguard.captcha-guard@1 contribution sink.
type CaptchaGuardSink interface {
	AddCaptchaGuard(access.CaptchaGuard) error
}

// NewRollbackHooks constructs the passive contribution receiver for risk.rollback-hooks@1.
func NewRollbackHooks() *RollbackHooks {
	return registry.NewRollbackHooks()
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
	Clock        clock.Source
	Random       io.Reader
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	return &store.RiskStore{
		DB:     in.Database,
		Tx:     in.Transactions,
		Clock:  in.Clock,
		Random: in.Random,
	}, nil
}

type AntiFraudInputs struct {
	Store         api.Store
	RollbackHooks *RollbackHooks
	RuntimeCfg    runtimecfg.Reader
	Clock         clock.Source
	Logger        *slog.Logger
}

func BindAntiFraud(in AntiFraudInputs) (result api.AntiFraudService, err error) {
	hooks := in.RollbackHooks
	if hooks == nil {
		hooks = NewRollbackHooks()
	}
	return &antifraud.Service{
		Store:      in.Store,
		Hooks:      hooks.Seal(),
		RuntimeCfg: in.RuntimeCfg,
		Clock:      in.Clock,
		Logger:     in.Logger,
	}, nil
}

type CaptchaGuardInputs struct {
	Store         api.Store
	Captcha       captchacontract.Verifier
	RuntimeCfg    runtimecfg.Reader
	HotCache      hotcache.Factory
	Clock         clock.Source
	Random        io.Reader
	CaptchaGuards CaptchaGuardSink
}

func RegisterCaptchaGuard(in CaptchaGuardInputs) (result api.CaptchaEngine, err error) {
	engine, err := captchaguard.NewGuardEngine(captchaguard.Options{
		Verifier:   in.Captcha,
		RuntimeCfg: in.RuntimeCfg,
		HotCache:   in.HotCache,
		Clock:      in.Clock,
		Random:     in.Random,
		Quarantine: in.Store,
	})
	if err != nil {
		return nil, err
	}
	if in.CaptchaGuards != nil {
		if err := in.CaptchaGuards.AddCaptchaGuard(engine.GuardFunc()); err != nil {
			return nil, err
		}
	}
	return engine, nil
}

type RouteInputs struct {
	Routes        transport.Routes
	Store         api.Store
	CaptchaEngine api.CaptchaEngine
	AntiFraud     api.AntiFraudService
	RuntimeCfg    runtimecfg.Reader
	Guard         Guard
	Responder     transport.Responder
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:         in.Store,
		CaptchaEngine: in.CaptchaEngine,
		AntiFraud:     in.AntiFraud,
		RuntimeCfg:    in.RuntimeCfg,
		Guard:         in.Guard,
		Responder:     in.Responder,
		Audit:         in.Audit,
		Admission:     in.Admission,
		Clock:         in.Clock,
	}.Register(in.Routes)
}

type WorkerInputs struct {
	AntiFraud api.AntiFraudService
	Logger    *slog.Logger
	Handlers  jobs.HandlerSink
	Schedules jobs.ScheduleSink
}

func RegisterWorker(in WorkerInputs) error {
	if in.Handlers == nil || in.Schedules == nil {
		return errors.New("domains.riskcontrol.worker requires handlers and schedules sinks")
	}
	w := worker.AntifraudWorker{
		Service: in.AntiFraud,
		Logger:  in.Logger,
	}
	if err := in.Handlers.AddHandler(w.HandlerSpec()); err != nil {
		return err
	}
	return in.Schedules.AddSchedule(worker.ScheduleSpec())
}
