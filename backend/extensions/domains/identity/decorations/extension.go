// Package decorations binds the digital decoration backpack, equipped state, and sticker validation leaf.
package decorations

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/decorations/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/identity/decorations/internal/http"
)

type Store = api.Store
type AccountDirectory = httpapi.AccountDirectory
type Guard = httpapi.Guard

type RouteInputs struct {
	Routes    transport.Routes
	Store     Store
	Accounts  AccountDirectory
	Guard     Guard
	Responder transport.Responder
	Audit     audit.Recorder
	Admission admission.Policy
	Clock     clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:     in.Store,
		Accounts:  in.Accounts,
		Guard:     in.Guard,
		Responder: in.Responder,
		Audit:     in.Audit,
		Admission: in.Admission,
		Clock:     in.Clock,
	}.Register(in.Routes)
}
