// Package secrets exposes non-cookie Bearer-authenticated admin reads of allowlisted deployment secrets.
package secrets

import (
	"errors"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	secretport "github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/secrets/internal/httpapi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/secrets/internal/read"
)

type Guard interface {
	RequirePermission(permission string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireBearerOnly(permission string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type Inputs struct {
	Routes    transport.Routes
	Secrets   secretport.Reader
	Guard     Guard
	Responder transport.Responder
	Audit     audit.Recorder
}

func Register(in Inputs) error {
	if in.Routes == nil || in.Guard == nil || in.Responder == nil || in.Audit == nil {
		return errors.New("domains.secrets.http requires routes, bearer guard, responder, and audit recorder")
	}
	svc := read.Service{Reader: in.Secrets, Audit: in.Audit}
	for _, rt := range []transport.Route{
		{
			ID:             "GET /api/v1/admin/secrets",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/secrets",
			OperationOwner: "secrets",
			OperationName:  "GET /api/v1/admin/secrets",
			Permission:     "admin.secrets.read",
			Handle:         httpapi.InventoryHandler(svc, in.Guard, in.Responder),
		},
		{
			ID:             "GET /api/v1/admin/secrets/{resource}",
			Method:         http.MethodGet,
			Path:           "/api/v1/admin/secrets/{resource}",
			OperationOwner: "secrets",
			OperationName:  "GET /api/v1/admin/secrets/{resource}",
			Permission:     "admin.secrets.read",
			Handle:         httpapi.Handler(svc, in.Guard, in.Responder),
		},
	} {
		if err := in.Routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}
