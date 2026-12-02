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
	return BindHTTP(out, identity, images, cookies, codec, nil)
}
func BindHTTP(out transport.Routes, identity Identity, images Signer, cookies Cookies, codec JSON, policy admission.Policy) error {
	const name = "GET /user/avatar/preUpload"
	return out.AddRoute(transport.Route{ID: name, Method: http.MethodGet, Path: "/user/avatar/preUpload", OperationOwner: "avatar", OperationName: name, Handle: httpapi.AdmitUpload(identity, images, cookies, codec, policy)})
}
