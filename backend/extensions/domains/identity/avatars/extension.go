package avatars

import (
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/identity/avatars/internal/http"
)

type Identity = httpapi.Identity
type Signer = httpapi.Signer
type Cookies = httpapi.Cookies
type JSON = httpapi.JSON

func RegisterHTTP(out transport.Routes, identity Identity, images Signer, cookies Cookies, codec JSON) error {
	return BindHTTP(HTTPInputs{Routes: out, Subjects: identity, Images: images, Cookies: cookies, JSON: codec})
}

type HTTPInputs struct {
	Routes    transport.Routes
	Subjects  Identity
	Images    Signer
	Cookies   Cookies
	JSON      JSON
	Admission admission.Policy
}

func BindHTTP(in HTTPInputs) error {
	const name = "GET /user/avatar/preUpload"
	return in.Routes.AddRoute(transport.Route{ID: name, Method: http.MethodGet, Path: "/user/avatar/preUpload", OperationOwner: "avatar", OperationName: name, Handle: httpapi.AdmitUpload(in.Subjects, in.Images, in.Cookies, in.JSON, in.Admission)})
}
