// Package oembed provides OpenGraph, Twitter Card, and oEmbed 1.0 metadata discovery
// backed by the passive embed.metadata@1 slot and optional built-in domain fallbacks.
package oembed

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/site/oembed/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/oembed/internal/policy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/oembed/internal/registry"
)

type Providers = registry.Providers
type VideoCards = httpapi.VideoCards
type WorkLookup = httpapi.WorkLookup

func NewProviders() *Providers {
	return registry.NewProviders()
}

type HTTPInputs struct {
	Providers  *Providers
	Responder  transport.Responder
	RuntimeCfg runtimecfg.Reader
	VideoCards VideoCards
	Works      WorkLookup
	Admission  admission.Policy
	Clock      clock.Source
	Schemas    runtimecfg.SchemaSink
	Routes     transport.Routes
}

func RegisterHTTP(in HTTPInputs) error {
	if in.Responder == nil || in.Routes == nil {
		return errors.New("domains.oembed.http requires responder and routes")
	}
	if in.Schemas != nil {
		if err := in.Schemas.AddSchema(policy.SchemaSpec()); err != nil {
			return err
		}
	}
	providers := in.Providers
	if providers == nil {
		providers = NewProviders()
	}
	return httpapi.Handlers{
		Providers:  providers.Seal(),
		Responder:  in.Responder,
		RuntimeCfg: in.RuntimeCfg,
		VideoCards: in.VideoCards,
		Works:      in.Works,
		Admission:  in.Admission,
		Clock:      in.Clock,
	}.Register(in.Routes)
}
