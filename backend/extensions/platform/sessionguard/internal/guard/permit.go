package guard

import (
	"context"
	"fmt"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/cookie"
	"github.com/reina0721/dokidoki/backend/extensions/platform/sessionguard/internal/subject"
	"io"
	"net/http"
	"strconv"
)

// IdentityStore separates the path permission from proof of ownership of the session.
type IdentityStore interface {
	AllowedPath(ctx context.Context, subject subject.AccountSubject, path string) (bool, error)
	ValidSession(ctx context.Context, subject subject.AccountSubject, token string) (bool, error)
}

type Auth struct {
	identity IdentityStore
}

func NewAuth(identity IdentityStore) *Auth {
	return &Auth{identity: identity}
}

type SubjectSource uint8

const (
	ByUUID SubjectSource = iota
	ByUID
)

func (a *Auth) permit(w http.ResponseWriter, r *http.Request, by SubjectSource) (subject.AccountSubject, bool) {
	var actor subject.AccountSubject
	switch by {
	case ByUID:
		uid, ok := subject.DecimalPrefix(cookie.CookieValue(r, "uid"))
		if !ok {
			denyPath(w, "UID: NaN", r.URL.Path)
			return actor, false
		}
		if uid < 0 || uid > subject.MaxUID {
			denyPath(w, "UID: "+strconv.FormatInt(uid, 10), r.URL.Path)
			return actor, false
		}
		actor.UID = &uid
	case ByUUID:
		actor.UUID = cookie.CookieValue(r, "uuid")
	default:
		writeRBACError(w, http.StatusInternalServerError, "在 Controller 层执行 RBAC 鉴权时出现错误，未知错误")
		return actor, false
	}
	return actor, a.AllowTarget(w, r, actor)
}

// AllowTarget checks the request path for a subject without granting it a session.
func (a *Auth) AllowTarget(w http.ResponseWriter, r *http.Request, subject subject.AccountSubject) bool {
	if subject.UUID == "" && subject.UID == nil {
		writeRBACError(w, http.StatusInternalServerError, "用户执行 RBAC 鉴权时失败，未提供 UUID 或 UID")
		return false
	}
	allowed, err := a.identity.AllowedPath(r.Context(), subject, r.URL.Path)
	if err != nil {
		writeRBACError(w, http.StatusInternalServerError, "用户执行 RBAC 鉴权时出现错误，未知错误")
		return false
	}
	if !allowed {
		name := "UUID: " + subject.UUID
		if subject.UID != nil {
			name = "UID: " + strconv.FormatInt(*subject.UID, 10)
		}
		denyPath(w, name, r.URL.Path)
	}
	return allowed
}

func denyPath(w http.ResponseWriter, name, path string) {
	message := fmt.Sprintf("用户 %s 在访问 %s 的权限不足，或者用户不存在", name, path)
	writeRBACError(w, http.StatusForbidden, message)
}
func writeRBACError(w http.ResponseWriter, status int, message string) {
	// A rejected path ends the request before credentialed CORS is applied.
	w.Header().Del("Access-Control-Allow-Origin")
	w.Header().Del("Access-Control-Allow-Credentials")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, message)
}

func (a *Auth) Permit(w http.ResponseWriter, r *http.Request, byUID bool) (subject.AccountSubject, bool) {
	if byUID {
		return a.permit(w, r, ByUID)
	}
	return a.permit(w, r, ByUUID)
}
func (a *Auth) ValidSession(ctx context.Context, s subject.AccountSubject, token string) (bool, error) {
	return a.identity.ValidSession(ctx, s, token)
}
func (a *Auth) AllowedPath(ctx context.Context, s subject.AccountSubject, path string) (bool, error) {
	return a.identity.AllowedPath(ctx, s, path)
}
