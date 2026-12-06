package http

import (
	"context"
	"errors"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/internal/service"
)

type Guard interface {
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type UseCases interface {
	RequestExport(ctx context.Context, accountID string) (service.CreatedExport, error)
	ListExports(ctx context.Context, accountID string, skip, limit int64) (api.ListResult, error)
	GetDownloadGrant(ctx context.Context, accountID, exportID string) (service.DownloadGrant, error)
}

func Register(routes transport.Routes, uc UseCases, guard Guard, resp transport.Responder) error {
	create := guard.RequireSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		w.Header().Set("Cache-Control", "no-store")
		created, err := uc.RequestExport(r.Context(), p.AccountID)
		if err != nil {
			writeServiceError(resp, w, r, err)
			return
		}
		resp.Created(w, r, CreatedExportData{
			ExportID:            created.ExportID,
			Status:              created.Status,
			ArchivePassword:     created.ArchivePassword,
			ArchivePasswordHint: created.ArchivePasswordHint,
			RequestedAt:         formatMillis(created.RequestedAt),
		})
	})

	list := guard.RequireSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		w.Header().Set("Cache-Control", "no-store")
		pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 50, nil, "", "")
		if len(errs) > 0 {
			transport.WriteError(resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "dataexport.invalid_pagination", nil, errs...)
			return
		}
		res, err := uc.ListExports(r.Context(), p.AccountID, pg.Skip(), int64(pg.PageSize))
		if err != nil {
			writeServiceError(resp, w, r, err)
			return
		}
		items := make([]ExportListItemData, 0, len(res.Items))
		for _, rec := range res.Items {
			item := ExportListItemData{
				ExportID:            rec.ExportID,
				Status:              rec.Status,
				FileSizeBytes:       rec.FileSizeBytes,
				ArchivePasswordHint: rec.ArchivePasswordHint,
				RequestedAt:         formatMillis(rec.RequestedAt),
				ErrorCode:           rec.ErrorCode,
			}
			if rec.ReadyAt != nil {
				item.ReadyAt = formatMillis(*rec.ReadyAt)
			}
			if rec.ExpiresAt != nil {
				item.ExpiresAt = formatMillis(*rec.ExpiresAt)
			}
			items = append(items, item)
		}
		hasMore := int64(pg.Page*pg.PageSize) < res.Total
		resp.OK(w, r, items, &transport.Meta{
			Page: &transport.PageMeta{
				Page:     pg.Page,
				PageSize: pg.PageSize,
				Total:    res.Total,
				HasMore:  hasMore,
			},
		})
	})

	download := guard.RequireSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		w.Header().Set("Cache-Control", "no-store")
		exportID := r.PathValue("exportId")
		grant, err := uc.GetDownloadGrant(r.Context(), p.AccountID, exportID)
		if err != nil {
			writeServiceError(resp, w, r, err)
			return
		}
		resp.OK(w, r, DownloadGrantData{
			DownloadURL:   grant.DownloadURL,
			ExpiresAt:     formatMillis(grant.ExpiresAt),
			FileSizeBytes: grant.FileSizeBytes,
		})
	})

	for _, rt := range []transport.Route{
		{Method: http.MethodPost, Path: "/api/v1/me/data-exports", Handle: create},
		{Method: http.MethodGet, Path: "/api/v1/me/data-exports", Handle: list},
		{Method: http.MethodGet, Path: "/api/v1/me/data-exports/{exportId}/download", Handle: download},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "dataexport"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func writeServiceError(resp transport.Responder, w http.ResponseWriter, r *http.Request, err error) {
	var cd service.CooldownError
	if errors.As(err, &cd) {
		transport.WriteRetryAfterError(resp, w, r, locales.Catalog(), http.StatusTooManyRequests, cd.RetryAfterSeconds, "dataexport.cooldown_active", nil)
		return
	}
	var rl service.RateLimitError
	if errors.As(err, &rl) {
		transport.WriteRetryAfterError(resp, w, r, locales.Catalog(), http.StatusTooManyRequests, rl.RetryAfterSeconds, "dataexport.rate_limited", nil)
		return
	}
	switch {
	case errors.Is(err, api.ErrInvalidExportID):
		transport.WriteError(resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "dataexport.invalid_id", nil)
	case errors.Is(err, api.ErrNotFound):
		transport.WriteError(resp, w, r, locales.Catalog(), http.StatusNotFound, "dataexport.not_found", nil)
	case errors.Is(err, api.ErrNotReady):
		transport.WriteError(resp, w, r, locales.Catalog(), http.StatusConflict, "dataexport.not_ready", nil)
	case errors.Is(err, api.ErrFailed):
		transport.WriteError(resp, w, r, locales.Catalog(), http.StatusConflict, "dataexport.failed", nil)
	case errors.Is(err, api.ErrExpired):
		transport.WriteError(resp, w, r, locales.Catalog(), http.StatusGone, "dataexport.expired", nil)
	default:
		transport.WriteError(resp, w, r, locales.Catalog(), http.StatusServiceUnavailable, "dataexport.service_unavailable", nil)
	}
}
