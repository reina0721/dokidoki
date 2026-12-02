package cookie

import (
	"net/http"
	"slices"
	"time"
)

const (
	hintCookie = "user-data-bootstrap-hint"
	cookieAge  = 365 * 24 * time.Hour
)

// Cookies retains the raw fields supplied by the browser. A UID can be "0".
type Cookies = struct {
	UID           string
	UUID          string
	Token         string
	Email         string
	BootstrapHint string
}

// CookieValue returns the first matching request cookie, or an empty string.
func CookieValue(r *http.Request, name string) string {
	if c, err := r.Cookie(name); err == nil {
		return c.Value
	}
	return ""
}

func ReadCookies(r *http.Request) (values Cookies) {
	// Decode the header once. The first cookie on the wire wins.
	for _, cookie := range slices.Backward(r.Cookies()) {
		switch cookie.Name {
		case "uid":
			values.UID = cookie.Value
		case "uuid":
			values.UUID = cookie.Value
		case "token":
			values.Token = cookie.Value
		case "email":
			values.Email = cookie.Value
		case hintCookie:
			values.BootstrapHint = cookie.Value
		}
	}
	return values
}
