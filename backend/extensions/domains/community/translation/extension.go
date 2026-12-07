// Package translation binds the community UGC on-demand machine translation
// proxy, content-keyed L1/L2 cache, daily quota store, and admin cache controls.
package translation

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/translate"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/translation/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/translation/internal/config"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/translation/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/translation/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type Guard = httpapi.Guard
type PeerExtractor = httpapi.PeerExtractor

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
	Database docconn.Connection
	HotCache hotcache.Factory
	Clock    clock.Source
}

type StoreOutputs struct {
	Store api.Store
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	return StoreOutputs{
		Store: store.New(in.Database, in.HotCache, in.Clock),
	}, nil
}

type RouteInputs struct {
	Routes        transport.Routes
	Store         api.Store
	Guard         Guard
	Responder     transport.Responder
	Translator    translate.Translator
	RuntimeCfg    runtimecfg.Reader
	Admission     admission.Policy
	Audit         audit.Recorder
	Clock         clock.Source
	PeerExtractor PeerExtractor
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:         in.Store,
		Guard:         in.Guard,
		Responder:     in.Responder,
		Translator:    in.Translator,
		RuntimeCfg:    in.RuntimeCfg,
		Admission:     in.Admission,
		Audit:         in.Audit,
		Clock:         in.Clock,
		PeerExtractor: in.PeerExtractor,
	}.Register(in.Routes)
}
