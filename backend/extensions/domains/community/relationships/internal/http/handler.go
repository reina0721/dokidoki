package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/locales"
)

type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type Handlers struct {
	Store     api.Store
	Guard     Guard
	Responder transport.Responder
	Admission admission.Policy
	Clock     clock.Source
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodPut, Path: "/api/v1/me/following/{uid}", Handle: h.Guard.RequireActiveSession(h.follow)},
		{Method: http.MethodDelete, Path: "/api/v1/me/following/{uid}", Handle: h.Guard.RequireSession(h.unfollow)},
		{Method: http.MethodGet, Path: "/api/v1/users/{uid}/relationship-stats", Handle: h.Guard.Optional(h.stats)},
		{Method: http.MethodGet, Path: "/api/v1/users/{uid}/following", Handle: h.Guard.Optional(h.list(true))},
		{Method: http.MethodGet, Path: "/api/v1/users/{uid}/followers", Handle: h.Guard.Optional(h.list(false))},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "relationships"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func parseUID(r *http.Request) (int64, bool) {
	uid, err := strconv.ParseInt(r.PathValue("uid"), 10, 64)
	return uid, err == nil && uid > 0
}

func (h Handlers) follow(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, ok := parseUID(r)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.invalid_uid")
		return
	}
	if uid == p.UID {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.cannot_follow_self")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "relationships.rate_limited", nil)
		return
	}
	defer release()
	err := h.Store.Follow(r.Context(), p.AccountID, uid, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, FollowStateData{UID: uid, Following: true})
	case errors.Is(err, api.ErrCannotFollowSelf):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.cannot_follow_self")
	case errors.Is(err, api.ErrTargetNotFound):
		h.writeErr(w, r, http.StatusNotFound, "relationships.target_not_found")
	case errors.Is(err, api.ErrBlocked):
		h.writeErr(w, r, http.StatusForbidden, "relationships.blocked")
	case errors.Is(err, api.ErrFollowingLimitExceeded):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.following_limit_exceeded")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "relationships.service_unavailable")
	}
}

func (h Handlers) unfollow(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, ok := parseUID(r)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.invalid_uid")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "relationships.rate_limited", nil)
		return
	}
	defer release()
	err := h.Store.Unfollow(r.Context(), p.AccountID, uid)
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrTargetNotFound):
		h.writeErr(w, r, http.StatusNotFound, "relationships.target_not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "relationships.service_unavailable")
	}
}

func (h Handlers) stats(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	uid, ok := parseUID(r)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.invalid_uid")
		return
	}
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	st, err := h.Store.Stats(r.Context(), uid, viewerID)
	switch {
	case err == nil:
		h.Responder.OK(w, r, StatsData{
			UID:            st.UID,
			FollowingCount: st.FollowingCount,
			FollowersCount: st.FollowersCount,
			IsFollowing:    st.IsFollowing,
			IsFollowedBy:   st.IsFollowedBy,
		})
	case errors.Is(err, api.ErrTargetNotFound):
		h.writeErr(w, r, http.StatusNotFound, "relationships.target_not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "relationships.service_unavailable")
	}
}

func (h Handlers) list(following bool) func(http.ResponseWriter, *http.Request, *access.Principal) {
	return func(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
		uid, ok := parseUID(r)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.invalid_uid")
			return
		}
		pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
		if len(errs) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.invalid_pagination", errs...)
			return
		}
		var viewerID string
		if viewer != nil {
			viewerID = viewer.AccountID
		}
		q := api.PageQuery{TargetUID: uid, ViewerAccountID: viewerID, Page: pg.Page, PageSize: pg.PageSize}
		var (
			rows  []api.RelationUser
			total int64
			err   error
		)
		if following {
			rows, total, err = h.Store.ListFollowing(r.Context(), q)
		} else {
			rows, total, err = h.Store.ListFollowers(r.Context(), q)
		}
		switch {
		case err == nil:
			out := make([]RelationUserData, 0, len(rows))
			for _, row := range rows {
				out = append(out, toUserData(row))
			}
			h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
				Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
			}})
		case errors.Is(err, api.ErrTargetNotFound):
			h.writeErr(w, r, http.StatusNotFound, "relationships.target_not_found")
		case errors.Is(err, api.ErrPrivacyRestricted):
			h.writeErr(w, r, http.StatusForbidden, "relationships.privacy_restricted")
		default:
			h.writeErr(w, r, http.StatusServiceUnavailable, "relationships.service_unavailable")
		}
	}
}
