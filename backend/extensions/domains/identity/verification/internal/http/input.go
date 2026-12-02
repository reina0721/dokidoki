package factorhttp

import (
	"context"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/maillocale"
)

type FactorInput struct {
	Language     maillocale.Choice `json:"-"`
	UUID         string            `json:"-"`
	Token        string            `json:"-"`
	Email        string            `json:"email"`
	Purpose      string            `json:"exclusiveBusinessName"`
	Locale       string            `json:"clientLanguage"`
	Template     *string           `json:"mailTemplate"`
	OTP          string            `json:"clientOtp"`
	OTPAuth      string            `json:"otpAuth"`
	PasswordHash string            `json:"passwordHash"`
	Code         string            `json:"verificationCode"`
}
type CookieValues = struct{ UID, UUID, Token, Email, BootstrapHint string }
type Cookies interface {
	Read(*http.Request) CookieValues
}
type JSON interface {
	Read(http.ResponseWriter, *http.Request, any) bool
	Write(http.ResponseWriter, any)
}

func handler(j JSON, cookie Cookies, call func(context.Context, FactorInput) any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in FactorInput
		if r.Method == http.MethodGet {
			in.Email = r.URL.Query().Get("email")
		} else if !j.Read(w, r, &in) {
			return
		}
		c := cookie.Read(r)
		in.UUID, in.Token = c.UUID, c.Token
		j.Write(w, call(r.Context(), in))
	}
}
func route(out transport.Routes, method, path string, h http.HandlerFunc) error {
	id := method + " " + path
	return out.AddRoute(transport.Route{ID: id, Method: method, Path: path, OperationOwner: "factors", OperationName: id, Handle: h})
}
