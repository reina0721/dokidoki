package http

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realname"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/compliance/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/compliance/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/compliance/internal/service"
)

type AccountSummary = domain.AccountSummary

type AccountDirectory interface {
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
}

type GovernanceGuard interface {
	CheckTargetAction(ctx context.Context, actorAccountID string, targetUID int64, action string) (string, error)
}

type Guard interface {
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireBearerOnly(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type UseCases interface {
	GetRealnameStatus(ctx context.Context, accountID string) (service.RealnameStatus, error)
	VerifyRealname(ctx context.Context, accountID string, in service.VerifyRealnameInput) (service.RealnameStatus, error)
	GetYouthMode(ctx context.Context, accountID string) (service.YouthModeStatus, error)
	UpdateYouthMode(ctx context.Context, accountID string, in service.UpdateYouthModeInput) (service.YouthModeStatus, error)
	RecordHeartbeat(ctx context.Context, accountID string, deltaSeconds int) (service.YouthModeStatus, error)
	ExtendYouthMode(ctx context.Context, accountID, pin string, extendMinutes int) (service.YouthModeStatus, error)
}

type AdminUseCases interface {
	AdminUnbindRealname(ctx context.Context, actorAccountID, targetAccountID string) (bool, error)
	AdminResetYouthModePin(ctx context.Context, actorAccountID, targetAccountID string) (service.YouthModeStatus, error)
}

func Register(routes transport.Routes, uc UseCases, guard Guard, resp transport.Responder) error {
	return RegisterWithAdmin(routes, uc, guard, resp, nil, nil)
}

func RegisterWithAdmin(routes transport.Routes, uc UseCases, guard Guard, resp transport.Responder, accounts AccountDirectory, governance GovernanceGuard) error {
	getRealname := guard.RequireSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		w.Header().Set("Cache-Control", "no-store")
		st, err := uc.GetRealnameStatus(r.Context(), p.AccountID)
		if err != nil {
			writeServiceError(resp, w, r, err)
			return
		}
		resp.OK(w, r, mapRealname(st))
	})

	postRealname := guard.RequireSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		w.Header().Set("Cache-Control", "no-store")
		var req VerifyRealnameRequest
		if !resp.Decode(w, r, &req) {
			return
		}
		st, err := uc.VerifyRealname(r.Context(), p.AccountID, service.VerifyRealnameInput{
			FullName:       req.FullName,
			DocumentType:   req.DocumentType,
			DocumentNumber: req.DocumentNumber,
		})
		if err != nil {
			writeServiceError(resp, w, r, err)
			return
		}
		resp.Created(w, r, mapRealname(st))
	})

	getYouthMode := guard.RequireSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		w.Header().Set("Cache-Control", "no-store")
		st, err := uc.GetYouthMode(r.Context(), p.AccountID)
		if err != nil {
			writeServiceError(resp, w, r, err)
			return
		}
		resp.OK(w, r, mapYouthMode(st))
	})

	putYouthMode := guard.RequireSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		w.Header().Set("Cache-Control", "no-store")
		var req UpdateYouthModeRequest
		if !resp.Decode(w, r, &req) {
			return
		}
		st, err := uc.UpdateYouthMode(r.Context(), p.AccountID, service.UpdateYouthModeInput{
			Enabled:           req.Enabled,
			Pin:               req.Pin,
			NewPin:            req.NewPin,
			CurfewStartHour:   req.CurfewStartHour,
			CurfewEndHour:     req.CurfewEndHour,
			DailyLimitMinutes: req.DailyLimitMinutes,
			Timezone:          req.Timezone,
		})
		if err != nil {
			writeServiceError(resp, w, r, err)
			return
		}
		resp.OK(w, r, mapYouthMode(st))
	})

	postHeartbeat := guard.RequireSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		w.Header().Set("Cache-Control", "no-store")
		var req HeartbeatRequest
		if !resp.Decode(w, r, &req) {
			return
		}
		st, err := uc.RecordHeartbeat(r.Context(), p.AccountID, req.DeltaSeconds)
		if err != nil {
			writeServiceError(resp, w, r, err)
			return
		}
		resp.OK(w, r, mapYouthMode(st))
	})

	postExtend := guard.RequireSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		w.Header().Set("Cache-Control", "no-store")
		var req ExtendYouthModeRequest
		if !resp.Decode(w, r, &req) {
			return
		}
		st, err := uc.ExtendYouthMode(r.Context(), p.AccountID, req.Pin, req.ExtendMinutes)
		if err != nil {
			writeServiceError(resp, w, r, err)
			return
		}
		resp.OK(w, r, mapYouthMode(st))
	})

	adminGetCompliance := guard.RequirePermission("admin.users.read", func(w http.ResponseWriter, r *http.Request, _ access.Principal) {
		w.Header().Set("Cache-Control", "no-store")
		uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
		if err != nil || uid <= 0 {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "compliance.invalid_input", nil)
			return
		}
		if accounts == nil {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusServiceUnavailable, "compliance.service_unavailable", nil)
			return
		}
		acc, found, err := accounts.ByUID(r.Context(), uid)
		if err != nil {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusServiceUnavailable, "compliance.service_unavailable", nil)
			return
		}
		if !found {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusNotFound, "compliance.invalid_input", nil)
			return
		}
		rn, err := uc.GetRealnameStatus(r.Context(), acc.AccountID)
		if err != nil {
			writeServiceError(resp, w, r, err)
			return
		}
		ym, err := uc.GetYouthMode(r.Context(), acc.AccountID)
		if err != nil {
			writeServiceError(resp, w, r, err)
			return
		}
		resp.OK(w, r, AdminComplianceData{
			AccountID: acc.AccountID,
			UID:       acc.UID,
			Realname:  mapRealname(rn),
			YouthMode: mapYouthMode(ym),
		})
	})

	adminUnbindRealname := guard.RequireBearerOnly("admin.accounts.moderate", func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		w.Header().Set("Cache-Control", "no-store")
		uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
		if err != nil || uid <= 0 {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "compliance.invalid_input", nil)
			return
		}
		adminUC, ok := uc.(AdminUseCases)
		if !ok || accounts == nil {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusServiceUnavailable, "compliance.service_unavailable", nil)
			return
		}
		if governance != nil {
			violation, gErr := governance.CheckTargetAction(r.Context(), p.AccountID, uid, "factor_unbind")
			if gErr != nil {
				transport.WriteError(resp, w, r, locales.Catalog(), http.StatusServiceUnavailable, "compliance.service_unavailable", nil)
				return
			}
			if violation != "" {
				status := http.StatusConflict
				if violation == "privilege_hierarchy_denied" {
					status = http.StatusForbidden
				}
				transport.WriteError(resp, w, r, locales.Catalog(), status, "compliance.verification_rejected", nil)
				return
			}
		}
		acc, found, err := accounts.ByUID(r.Context(), uid)
		if err != nil {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusServiceUnavailable, "compliance.service_unavailable", nil)
			return
		}
		if !found {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusNotFound, "compliance.invalid_input", nil)
			return
		}
		if _, err := adminUC.AdminUnbindRealname(r.Context(), p.AccountID, acc.AccountID); err != nil {
			writeServiceError(resp, w, r, err)
			return
		}
		resp.NoContent(w, r)
	})

	adminResetYouthPin := guard.RequirePermission("admin.accounts.moderate", func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		w.Header().Set("Cache-Control", "no-store")
		uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
		if err != nil || uid <= 0 {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "compliance.invalid_input", nil)
			return
		}
		adminUC, ok := uc.(AdminUseCases)
		if !ok || accounts == nil {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusServiceUnavailable, "compliance.service_unavailable", nil)
			return
		}
		acc, found, err := accounts.ByUID(r.Context(), uid)
		if err != nil {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusServiceUnavailable, "compliance.service_unavailable", nil)
			return
		}
		if !found {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusNotFound, "compliance.invalid_input", nil)
			return
		}
		st, err := adminUC.AdminResetYouthModePin(r.Context(), p.AccountID, acc.AccountID)
		if err != nil {
			writeServiceError(resp, w, r, err)
			return
		}
		resp.OK(w, r, mapYouthMode(st))
	})

	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/me/realname-verification", Handle: getRealname},
		{Method: http.MethodPost, Path: "/api/v1/me/realname-verification", Handle: postRealname},
		{Method: http.MethodGet, Path: "/api/v1/me/youth-mode", Handle: getYouthMode},
		{Method: http.MethodPut, Path: "/api/v1/me/youth-mode", Handle: putYouthMode},
		{Method: http.MethodPost, Path: "/api/v1/me/youth-mode/heartbeat", Handle: postHeartbeat},
		{Method: http.MethodPost, Path: "/api/v1/me/youth-mode/extend", Handle: postExtend},
		{Method: http.MethodGet, Path: "/api/v1/admin/users/{uid}/compliance", Permission: "admin.users.read", Handle: adminGetCompliance},
		{Method: http.MethodDelete, Path: "/api/v1/admin/users/{uid}/compliance/realname", Permission: "admin.accounts.moderate", Handle: adminUnbindRealname},
		{Method: http.MethodPost, Path: "/api/v1/admin/users/{uid}/compliance/youth-mode/reset-pin", Permission: "admin.accounts.moderate", Handle: adminResetYouthPin},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "compliance"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func mapRealname(st service.RealnameStatus) RealnameVerificationData {
	return RealnameVerificationData{
		Verified:       st.Verified,
		Adult:          st.Adult,
		BirthYearMonth: st.BirthYearMonth,
		MaskedName:     st.MaskedName,
		MaskedDocument: st.MaskedDocument,
		VerifiedAt:     formatMillis(st.VerifiedAt),
	}
}

func mapYouthMode(st service.YouthModeStatus) YouthModeData {
	out := YouthModeData{
		Enabled:           st.Enabled,
		CurfewStartHour:   st.CurfewStartHour,
		CurfewEndHour:     st.CurfewEndHour,
		DailyLimitMinutes: st.DailyLimitMinutes,
		UsedSecondsToday:  st.UsedSecondsToday,
		RemainingSeconds:  st.RemainingSeconds,
		Timezone:          st.Timezone,
		Locked:            st.Locked,
		LockReason:        st.LockReason,
	}
	if st.ExtendedUntil != nil {
		out.ExtendedUntil = formatMillis(*st.ExtendedUntil)
	}
	return out
}

func writeServiceError(resp transport.Responder, w http.ResponseWriter, r *http.Request, err error) {
	var rl service.RateLimitError
	if errors.As(err, &rl) {
		transport.WriteRetryAfterError(resp, w, r, locales.Catalog(), http.StatusTooManyRequests, rl.RetryAfterSeconds, "compliance.rate_limited", nil)
		return
	}
	switch {
	case errors.Is(err, api.ErrInvalidInput):
		transport.WriteError(resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "compliance.invalid_input", nil)
	case errors.Is(err, realname.ErrInvalidDocument):
		transport.WriteError(resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "compliance.invalid_document", nil)
	case errors.Is(err, api.ErrAlreadyVerified):
		transport.WriteError(resp, w, r, locales.Catalog(), http.StatusConflict, "compliance.already_verified", nil)
	case errors.Is(err, api.ErrDocumentAlreadyUsed):
		transport.WriteError(resp, w, r, locales.Catalog(), http.StatusConflict, "compliance.document_already_used", nil)
	case errors.Is(err, realname.ErrRejected):
		transport.WriteError(resp, w, r, locales.Catalog(), http.StatusForbidden, "compliance.verification_rejected", nil)
	case errors.Is(err, realname.ErrUnavailable):
		transport.WriteError(resp, w, r, locales.Catalog(), http.StatusServiceUnavailable, "compliance.provider_unavailable", nil)
	case errors.Is(err, api.ErrInvalidPin):
		transport.WriteError(resp, w, r, locales.Catalog(), http.StatusForbidden, "compliance.invalid_pin", nil)
	case errors.Is(err, api.ErrYouthModeNotEnabled):
		transport.WriteError(resp, w, r, locales.Catalog(), http.StatusConflict, "compliance.youth_mode_not_enabled", nil)
	default:
		transport.WriteError(resp, w, r, locales.Catalog(), http.StatusServiceUnavailable, "compliance.service_unavailable", nil)
	}
}
