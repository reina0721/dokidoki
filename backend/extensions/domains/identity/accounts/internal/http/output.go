package http

import (
	stdhttp "net/http"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/locales"
)

type Guard interface {
	Optional(func(stdhttp.ResponseWriter, *stdhttp.Request, *access.Principal)) stdhttp.HandlerFunc
	RequireSession(func(stdhttp.ResponseWriter, *stdhttp.Request, access.Principal)) stdhttp.HandlerFunc
}

type CookiePolicy interface {
	SetSession(w stdhttp.ResponseWriter, rawToken string, ttl time.Duration)
	ClearSession(w stdhttp.ResponseWriter)
}

type AuthSessionData struct {
	AccountID string `json:"accountId"`
	UID       int64  `json:"uid"`
	SessionID string `json:"sessionId"`
	Factor    string `json:"factor,omitempty"`
	ExpiresAt string `json:"expiresAt"`
}

type SessionStatusData struct {
	Authenticated bool   `json:"authenticated"`
	AccountID     string `json:"accountId,omitempty"`
	UID           *int64 `json:"uid,omitempty"`
	SessionID     string `json:"sessionId,omitempty"`
	AuthMethod    string `json:"authMethod,omitempty"`
}

type AvailabilityData struct {
	Email     string `json:"email"`
	Available bool   `json:"available"`
}

type EmailUpdatedData struct {
	Email string `json:"email"`
}

type PasswordUpdatedData struct {
	Updated bool `json:"updated"`
}

type PasswordResetData struct {
	Reset bool `json:"reset"`
}

func formatRFC3339Millis(ms int64) string {
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func (e endpoints) writeError(w stdhttp.ResponseWriter, r *stdhttp.Request, status int, code string, params map[string]any) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(e.responder, w, r, locales.Catalog(), status, code, params)
}
