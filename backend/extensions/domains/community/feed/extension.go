package feed

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/fanout"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/registry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/store"
)

type FollowingAuthors = httpapi.FollowingAuthors
type GroupAuthors = httpapi.GroupAuthors
type AuthorVideos = httpapi.AuthorVideos
type MomentAuthorFeed = httpapi.MomentAuthorFeed
type ProfileCards = httpapi.ProfileCards
type AliasReader = httpapi.AliasReader
type ContentPolicy = httpapi.ContentPolicy
type TagResolver = httpapi.TagResolver
type FeedPromotionInjector = httpapi.FeedPromotionInjector
type Guard = httpapi.Guard
type Sources = registry.Sources

func NewSources() *Sources {
	return registry.NewSources()
}

type SetupInputs struct {
	Schemas datastore.SchemaSink
}

func RegisterSetup(in SetupInputs) error {
	return in.Schemas.AddSchema(store.Schema())
}

type SchemaInputs struct {
	Schemas runtimecfg.SchemaSink
}

func RegisterSchema(in SchemaInputs) error {
	return in.Schemas.AddSchema(config.SchemaSpec())
}

type StoreInputs struct {
	Store      datastore.Store
	Clock      clock.Source
	RuntimeCfg runtimecfg.Reader
	Jobs       jobs.Enqueuer
}

type StoreOutputs struct {
	Store  api.Store
	Fanout api.Fanout
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	st := &store.FeedStore{
		Store: in.Store,
		Clock: in.Clock,
	}
	return StoreOutputs{
		Store: st,
		Fanout: &fanout.Service{
			Store:      st,
			Jobs:       in.Jobs,
			RuntimeCfg: in.RuntimeCfg,
			Clock:      in.Clock,
		},
	}, nil
}

type WorkerInputs struct {
	Store      api.Store
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
	Handlers   jobs.HandlerSink
}

func RegisterWorker(in WorkerInputs) error {
	return in.Handlers.AddHandler(fanout.WorkerHandler(in.Store, in.RuntimeCfg, in.Clock))
}

type RouteInputs struct {
	Routes       transport.Routes
	Sources      *Sources
	Following    FollowingAuthors
	Groups       GroupAuthors
	Videos       AuthorVideos
	Moments      MomentAuthorFeed
	Store        api.Store
	Profiles     ProfileCards
	Aliases      AliasReader
	Blocking     ContentPolicy
	Tags         TagResolver
	Promotions   FeedPromotionInjector
	Entitlements entitlement.Evaluator
	RuntimeCfg   runtimecfg.Reader
	Clock        clock.Source
	Guard        Guard
	Responder    transport.Responder
}

func RegisterHTTP(in RouteInputs) error {
	sources := in.Sources
	if sources == nil {
		sources = NewSources()
	}
	return httpapi.Handlers{
		Following:    in.Following,
		Groups:       in.Groups,
		Videos:       in.Videos,
		Moments:      in.Moments,
		Sources:      sources.Seal(),
		Store:        in.Store,
		Profiles:     in.Profiles,
		Aliases:      in.Aliases,
		Blocking:     in.Blocking,
		Tags:         in.Tags,
		Promotions:   in.Promotions,
		Entitlements: in.Entitlements,
		RuntimeCfg:   in.RuntimeCfg,
		Clock:        in.Clock,
		Guard:        in.Guard,
		Responder:    in.Responder,
	}.Register(in.Routes)
}
