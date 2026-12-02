package httpapi

import (
	"math"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
)

type JSON interface {
	Read(http.ResponseWriter, *http.Request, any) bool
	Write(http.ResponseWriter, any)
	Encode(http.ResponseWriter, any)
}
type Cookies interface {
	Read(*http.Request) struct{ UID, UUID, Token, Email, BootstrapHint string }
	Refresh(http.ResponseWriter, string, string)
	Clear(http.ResponseWriter)
	DecimalPrefix(string) (int64, bool)
}
type Decisions interface {
	Protect(bool, func(http.ResponseWriter), func(http.ResponseWriter, *http.Request, identity.Subject) (func(), bool)) http.HandlerFunc
}

func (h Handlers) rejectReply(reply profile.Reply) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) { h.JSON.Encode(w, response(reply)) }
}
func (h Handlers) rejectSession(message string) func(http.ResponseWriter) {
	return h.rejectReply(profile.Reply{Message: message})
}
func (h Handlers) body(w http.ResponseWriter, r *http.Request) (profile.Fields, bool) {
	var body profile.Fields
	ok := h.JSON.Read(w, r, &body)
	return body, ok
}

func profileFallback(cookie string, body profile.Fields, key string) string {
	if cookie != "" {
		return cookie
	}
	s, _ := body[key].(string)
	return s
}

func profileNumber(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		if math.Trunc(n) == n && math.Abs(n) <= float64((1<<53-1)) {
			return int64(n), true
		}
	case int32:
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	}
	return 0, false
}

type profileRequest struct {
	disposition audit.Outcome
	fields      profile.Fields
	target      string
	uid         int64
}

type response struct {
	Disposition         audit.Outcome  `json:"-"`
	Success             bool           `json:"success"`
	Message             string         `json:"message"`
	Result              any            `json:"result,omitempty"`
	UserSettings        profile.Fields `json:"userSettings,omitempty"`
	TotalCount          *int64         `json:"totalCount,omitempty"`
	Exists              *bool          `json:"exists,omitempty"`
	IsAvailableUsername *bool          `json:"isAvailableUsername,omitempty"`
	IsBlocked           *bool          `json:"isBlocked,omitempty"`
	IsBlockedByOther    *bool          `json:"isBlockedByOther,omitempty"`
	IsHidden            *bool          `json:"isHidden,omitempty"`
}

func (h Handlers) write(w http.ResponseWriter, reply profile.Reply) { h.JSON.Write(w, response(reply)) }
