package cookie

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/subject"
	"net/http"
	"time"
)

type CookiePolicy struct {
	domain string
	clock  clock.Source
}

func NewCookiePolicy(environment, rootDomain string) CookiePolicy {
	return WithClock(environment, rootDomain, nil)
}

func WithClock(environment, rootDomain string, source clock.Source) CookiePolicy {
	if environment == "dev" {
		rootDomain = ""
	}
	return CookiePolicy{domain: rootDomain, clock: source}
}

func (p CookiePolicy) Write(w http.ResponseWriter, values Cookies) {
	p.writeAll(w, values, clock.Now(p.clock).UTC().Add(cookieAge))
}

func (p CookiePolicy) writeAll(w http.ResponseWriter, values Cookies, expires time.Time) {
	p.set(w, "token", values.Token, http.SameSiteStrictMode, expires)
	p.set(w, "email", values.Email, http.SameSiteStrictMode, expires)
	p.set(w, "uid", values.UID, http.SameSiteLaxMode, expires)
	if expires.IsZero() {
		p.set(w, "uid", "", http.SameSiteStrictMode, expires)
	}
	p.set(w, "uuid", values.UUID, http.SameSiteStrictMode, expires)
	p.set(w, hintCookie, values.BootstrapHint, http.SameSiteLaxMode, expires)
}

// Refresh writes the two cross-site navigation cookies after a successful self lookup.
func (p CookiePolicy) Refresh(w http.ResponseWriter, uid, hint string) {
	if hint == "" {
		return
	}
	expires := clock.Now(p.clock).UTC().Add(cookieAge)
	p.set(w, "uid", uid, http.SameSiteLaxMode, expires)
	p.set(w, hintCookie, hint, http.SameSiteLaxMode, expires)
}

func (p CookiePolicy) WriteEmail(w http.ResponseWriter, email string) {
	p.set(w, "email", email, http.SameSiteStrictMode, clock.Now(p.clock).UTC().Add(cookieAge))
}

func (p CookiePolicy) Clear(w http.ResponseWriter) {
	p.writeAll(w, Cookies{}, time.Time{})
}

func (p CookiePolicy) set(w http.ResponseWriter, name, value string, mode http.SameSite, expires time.Time) {
	cookie := http.Cookie{
		Name: name, Value: value, Domain: p.domain, Path: "/",
		HttpOnly: true, Secure: true, SameSite: mode,
		MaxAge: int(cookieAge / time.Second), Expires: expires,
	}
	if expires.IsZero() {
		cookie.MaxAge = -1 // net/http serializes this as Max-Age=0.
		cookie.Expires = time.Unix(0, 0).UTC()
	}
	http.SetCookie(w, &cookie)
}
func (p CookiePolicy) Read(r *http.Request) Cookies           { return ReadCookies(r) }
func (p CookiePolicy) DecimalPrefix(raw string) (int64, bool) { return subject.DecimalPrefix(raw) }
