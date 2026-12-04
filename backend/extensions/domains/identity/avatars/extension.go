package avatars

import (
	"errors"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/identity/avatars/internal/http"
)

type Guard = httpapi.Guard
type Signer = httpapi.Signer

type HTTPInputs struct {
	Routes    transport.Routes
	Guard     Guard
	Images    Signer
	Responder transport.Responder
	Admission admission.Policy
}

func BindHTTP(in HTTPInputs) error {
	if in.Routes == nil || in.Guard == nil || in.Images == nil || in.Responder == nil {
		return errors.New("domains.avatars.http requires routes, guard, signer, and responder")
	}
	const name = "POST /api/v1/avatars/upload-sessions"
	return in.Routes.AddRoute(transport.Route{
		ID:             name,
		Method:         http.MethodPost,
		Path:           "/api/v1/avatars/upload-sessions",
		OperationOwner: "avatars",
		OperationName:  name,
		Handle:         httpapi.Handler(in.Guard, in.Images, in.Responder, in.Admission),
	})
}
