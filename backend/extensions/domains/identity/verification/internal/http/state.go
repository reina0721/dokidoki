package factorhttp

import (
	"context"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/action"
)

type State = api.FactorStates

type FactorOperations interface {
	CreateFactor(ctx context.Context, in action.Input, isTOTP bool) action.Factor
	ConfirmTOTP(ctx context.Context, in action.Input) action.Factor
	DeleteFactor(ctx context.Context, in action.Input, isTOTP bool) action.Factor
}

type Mail interface {
	SendCode(context.Context, action.Input, bool) action.Delivery
}

func Add(out transport.Routes, guard Guard, resp transport.Responder, state State, s FactorOperations, sender Mail) error {
	if err := addStates(out, guard, resp, state); err != nil {
		return err
	}
	if err := addDevices(out, guard, resp, s); err != nil {
		return err
	}
	return addSend(out, guard, resp, sender)
}

func addStates(out transport.Routes, guard Guard, resp transport.Responder, s State) error {
	if err := route(out, http.MethodGet, "/api/v1/auth/2fa/status", func(w http.ResponseWriter, r *http.Request) {
		writeState(resp, w, r, s.StateByEmail(r.Context(), r.URL.Query().Get("email")))
	}); err != nil {
		return err
	}
	return route(out, http.MethodGet, "/api/v1/me/2fa", guard.RequireSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		writeState(resp, w, r, s.StateBySession(r.Context(), p.AccountID, ""))
	}))
}
