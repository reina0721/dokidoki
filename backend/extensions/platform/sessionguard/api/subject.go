// Package api describes the proofs selected by the HTTP session guard.
package api

import (
	"context"
	"net/http"
)

// A non-nil UID distinguishes zero from an absent numeric identity.
type Subject = struct {
	UUID string
	UID  *int64
}

type SessionVerifier interface {
	ValidSession(context.Context, Subject, string) (bool, error)
}

type PathPermission interface {
	AllowedPath(context.Context, Subject, string) (bool, error)
}

type Decisions interface {
	Protect(bool, func(http.ResponseWriter), func(http.ResponseWriter, *http.Request, Subject) (func(), bool)) http.HandlerFunc
	Permit(http.ResponseWriter, *http.Request, bool) (Subject, bool)
	AllowTarget(http.ResponseWriter, *http.Request, Subject) bool
	SessionVerifier
	PathPermission
}
