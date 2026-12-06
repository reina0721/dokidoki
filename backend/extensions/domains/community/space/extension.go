// Package space binds the cross-genre single-user space search, tabbed aggregation, and work lookup leaf.
package space

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/space/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/space/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/space/internal/registry"
)

type Providers = registry.Providers
type EmbedResolvers = registry.EmbedResolvers
type AccountDirectory = httpapi.AccountDirectory
type Guard = httpapi.Guard
type InteractionPrivacy = httpapi.InteractionPrivacyReader
type Blocking = httpapi.BlockingRelations

func NewProviders() *Providers {
	return registry.NewProviders()
}

func NewEmbedResolvers() *EmbedResolvers {
	return registry.NewEmbedResolvers()
}

type EmbedInputs struct {
	Resolvers *EmbedResolvers
}

func BindEmbeds(in EmbedInputs) (lookup api.EmbedLookup, err error) {
	return in.Resolvers.Seal(), nil
}

type LookupInputs struct {
	Providers *Providers
}

type LookupOutputs struct {
	Lookup    api.WorkLookup
	Providers api.ProviderRegistry
}

func BindLookup(in LookupInputs) (out LookupOutputs, err error) {
	reg := in.Providers.Seal()
	return LookupOutputs{
		Lookup:    reg,
		Providers: reg,
	}, nil
}

type RouteInputs struct {
	Routes    transport.Routes
	Providers api.ProviderRegistry
	Accounts  AccountDirectory
	Guard     Guard
	Responder transport.Responder
	Privacy   InteractionPrivacy
	Blocking  Blocking
	Clock     clock.Source
	Admission admission.Policy
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Providers: in.Providers,
		Accounts:  in.Accounts,
		Guard:     in.Guard,
		Responder: in.Responder,
		Privacy:   in.Privacy,
		Blocking:  in.Blocking,
		Clock:     in.Clock,
		Admission: in.Admission,
	}.Register(in.Routes)
}
