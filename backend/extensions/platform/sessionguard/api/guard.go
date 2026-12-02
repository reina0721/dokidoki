package api

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/cookie"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/guard"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/subject"
	"net/http"
)

type Auth = guard.Auth
type IdentityStore = guard.IdentityStore
type SubjectSource = guard.SubjectSource

const (
	ByUUID = guard.ByUUID
	ByUID  = guard.ByUID
)

type CookiePolicy = cookie.CookiePolicy
type Cookies = cookie.Cookies

func NewAuth(i IdentityStore) *Auth                          { return guard.NewAuth(i) }
func NewAuditedAuth(i IdentityStore, r audit.Recorder) *Auth { return guard.NewAuditedAuth(i, r) }
func NewCookiePolicy(env, domain string) CookiePolicy        { return cookie.NewCookiePolicy(env, domain) }
func DecimalPrefix(s string) (int64, bool)                   { return subject.DecimalPrefix(s) }
func CookieValue(r *http.Request, name string) string        { return cookie.CookieValue(r, name) }
func ReadCookies(r *http.Request) Cookies                    { return cookie.ReadCookies(r) }
func Guard[T any](a *Auth, by SubjectSource, reject func(http.ResponseWriter), prepare func(http.ResponseWriter, *http.Request) (T, bool), action func(http.ResponseWriter, *http.Request, Subject, T)) http.HandlerFunc {
	return guard.Guard(a, by, reject, prepare, action)
}

const MaxUID = subject.MaxUID
