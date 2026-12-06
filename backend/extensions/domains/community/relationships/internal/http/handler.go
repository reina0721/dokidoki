package httpapi

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/locales"
)

const maxPeerRecommendLimit = 50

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
		{Method: http.MethodPatch, Path: "/api/v1/me/following/{uid}/type", Handle: h.Guard.RequireActiveSession(h.switchRelationType)},
		{Method: http.MethodPut, Path: "/api/v1/me/following/{uid}/alias", Handle: h.Guard.RequireActiveSession(h.setAlias)},
		{Method: http.MethodDelete, Path: "/api/v1/me/following/{uid}/alias", Handle: h.Guard.RequireSession(h.deleteAlias)},
		{Method: http.MethodGet, Path: "/api/v1/me/aliases", Handle: h.Guard.RequireSession(h.listAliases)},
		{Method: http.MethodGet, Path: "/api/v1/me/friends", Handle: h.Guard.RequireSession(h.listFriends)},
		{Method: http.MethodDelete, Path: "/api/v1/me/followers/{uid}", Handle: h.Guard.RequireSession(h.removeFollower)},
		{Method: http.MethodGet, Path: "/api/v1/users/{uid}/relationship-stats", Handle: h.Guard.Optional(h.stats)},
		{Method: http.MethodGet, Path: "/api/v1/users/{uid}/following", Handle: h.Guard.Optional(h.list(true))},
		{Method: http.MethodGet, Path: "/api/v1/users/{uid}/followers", Handle: h.Guard.Optional(h.list(false))},
		{Method: http.MethodGet, Path: "/api/v1/users/{uid}/mutual-follows", Handle: h.Guard.RequireSession(h.mutualFollows)},
		{Method: http.MethodGet, Path: "/api/v1/recommendations/people", Handle: h.Guard.RequireSession(h.recommendPeople)},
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

func validRelationType(raw string) bool {
	switch raw {
	case api.RelationNormal, api.RelationSpecial, api.RelationWhisper:
		return true
	default:
		return false
	}
}

type bodyWrapper struct {
	io.Reader
	io.Closer
}

func decodeOptionalJSON(resp transport.Responder, w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil || r.Body == http.NoBody || r.ContentLength == 0 {
		return true
	}
	var peek [1]byte
	n, err := r.Body.Read(peek[:])
	if n == 0 && errors.Is(err, io.EOF) {
		return true
	}
	cloned := *r
	cloned.Body = bodyWrapper{
		Reader: io.MultiReader(bytes.NewReader(peek[:n]), r.Body),
		Closer: r.Body,
	}
	return resp.Decode(w, &cloned, dst)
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
	var body followBody
	if !decodeOptionalJSON(h.Responder, w, r, &body) {
		return
	}
	relType := strings.TrimSpace(body.RelationType)
	if relType != "" && !validRelationType(relType) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.invalid_relation_type")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "relationships.rate_limited", nil)
		return
	}
	defer release()
	res, err := h.Store.FollowRelation(r.Context(), p.AccountID, uid, relType, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, FollowStateData{UID: uid, Following: true, RelationType: res.RelationType})
	case errors.Is(err, api.ErrCannotFollowSelf):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.cannot_follow_self")
	case errors.Is(err, api.ErrInvalidRelationType):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.invalid_relation_type")
	case errors.Is(err, api.ErrTargetNotFound):
		h.writeErr(w, r, http.StatusNotFound, "relationships.target_not_found")
	case errors.Is(err, api.ErrBlocked):
		h.writeErr(w, r, http.StatusForbidden, "relationships.blocked")
	case errors.Is(err, api.ErrFollowingLimitExceeded):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.following_limit_exceeded")
	case errors.Is(err, api.ErrSpecialLimitExceeded):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.special_following_limit_exceeded")
	case errors.Is(err, api.ErrWhisperLimitExceeded):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.whisper_following_limit_exceeded")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "relationships.service_unavailable")
	}
}

func (h Handlers) switchRelationType(w http.ResponseWriter, r *http.Request, p access.Principal) {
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
	var body switchRelationTypeBody
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	relType := strings.TrimSpace(body.RelationType)
	if !validRelationType(relType) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.invalid_relation_type")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "relationships.rate_limited", nil)
		return
	}
	defer release()
	res, err := h.Store.SwitchRelationType(r.Context(), p.AccountID, uid, relType, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, FollowStateData{UID: uid, Following: true, RelationType: res.RelationType})
	case errors.Is(err, api.ErrCannotFollowSelf):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.cannot_follow_self")
	case errors.Is(err, api.ErrInvalidRelationType):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.invalid_relation_type")
	case errors.Is(err, api.ErrTargetNotFound):
		h.writeErr(w, r, http.StatusNotFound, "relationships.target_not_found")
	case errors.Is(err, api.ErrNotFollowing):
		h.writeErr(w, r, http.StatusNotFound, "relationships.not_following")
	case errors.Is(err, api.ErrSpecialLimitExceeded):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.special_following_limit_exceeded")
	case errors.Is(err, api.ErrWhisperLimitExceeded):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.whisper_following_limit_exceeded")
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

func (h Handlers) removeFollower(w http.ResponseWriter, r *http.Request, p access.Principal) {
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
	err := h.Store.RemoveFollower(r.Context(), p.AccountID, uid)
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrTargetNotFound):
		h.writeErr(w, r, http.StatusNotFound, "relationships.target_not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "relationships.service_unavailable")
	}
}

func (h Handlers) setAlias(w http.ResponseWriter, r *http.Request, p access.Principal) {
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
	var body setAliasBody
	if !h.Responder.Decode(w, r, &body) {
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "relationships.rate_limited", nil)
		return
	}
	defer release()
	entry, err := h.Store.SetAlias(r.Context(), p.AccountID, uid, body.Alias, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, toAliasData(entry))
	case errors.Is(err, api.ErrInvalidAlias):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.invalid_alias")
	case errors.Is(err, api.ErrCannotFollowSelf):
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.cannot_follow_self")
	case errors.Is(err, api.ErrTargetNotFound):
		h.writeErr(w, r, http.StatusNotFound, "relationships.target_not_found")
	case errors.Is(err, api.ErrNotFollowing):
		h.writeErr(w, r, http.StatusNotFound, "relationships.not_following")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "relationships.service_unavailable")
	}
}

func (h Handlers) deleteAlias(w http.ResponseWriter, r *http.Request, p access.Principal) {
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
	err := h.Store.DeleteAlias(r.Context(), p.AccountID, uid)
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrTargetNotFound):
		h.writeErr(w, r, http.StatusNotFound, "relationships.target_not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "relationships.service_unavailable")
	}
}

func (h Handlers) listAliases(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 50, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListAliases(r.Context(), api.AliasListQuery{
		ViewerAccountID: p.AccountID,
		Page:            pg.Page,
		PageSize:        pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "relationships.service_unavailable")
		return
	}
	out := make([]AliasEntryData, 0, len(rows))
	for _, row := range rows {
		out = append(out, toAliasData(row))
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) listFriends(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListFriends(r.Context(), api.FriendsQuery{
		ViewerAccountID: p.AccountID,
		Page:            pg.Page,
		PageSize:        pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "relationships.service_unavailable")
		return
	}
	out := make([]RelationUserData, 0, len(rows))
	for _, row := range rows {
		out = append(out, toUserData(row))
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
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
			RelationType:   st.RelationType,
			IsMutual:       st.IsMutual,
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
		query := r.URL.Query()
		pg, errs := transport.ParseOffsetPage(query, 20, 100, nil, "", "")
		if len(errs) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.invalid_pagination", errs...)
			return
		}
		var (
			relType        string
			includeWhisper bool
		)
		if following {
			relType = strings.TrimSpace(query.Get("relationType"))
			if relType != "" && !validRelationType(relType) {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.invalid_relation_type")
				return
			}
			if rawInc := strings.TrimSpace(query.Get("includeWhisper")); rawInc != "" {
				parsed, parseErr := strconv.ParseBool(rawInc)
				if parseErr != nil {
					h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.invalid_query")
					return
				}
				includeWhisper = parsed
			}
			if includeWhisper || relType == api.RelationWhisper {
				w.Header().Set("Cache-Control", "no-store")
			}
		}
		var viewerID string
		if viewer != nil {
			viewerID = viewer.AccountID
		}
		q := api.PageQuery{
			TargetUID:       uid,
			ViewerAccountID: viewerID,
			Page:            pg.Page,
			PageSize:        pg.PageSize,
			RelationType:    relType,
			IncludeWhisper:  includeWhisper,
		}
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
		case errors.Is(err, api.ErrInvalidRelationType):
			h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.invalid_relation_type")
		case errors.Is(err, api.ErrTargetNotFound):
			h.writeErr(w, r, http.StatusNotFound, "relationships.target_not_found")
		case errors.Is(err, api.ErrPrivacyRestricted):
			h.writeErr(w, r, http.StatusForbidden, "relationships.privacy_restricted")
		default:
			h.writeErr(w, r, http.StatusServiceUnavailable, "relationships.service_unavailable")
		}
	}
}

func (h Handlers) mutualFollows(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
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
	res, err := h.Store.ListMutualFollows(r.Context(), api.MutualFollowsQuery{
		TargetUID:       uid,
		ViewerAccountID: p.AccountID,
		Page:            pg.Page,
		PageSize:        pg.PageSize,
	})
	switch {
	case err == nil:
		items := make([]RelationUserData, 0, len(res.Users))
		for _, u := range res.Users {
			items = append(items, toUserData(u))
		}
		h.Responder.OK(w, r, MutualFollowsData{
			TargetUID:  res.TargetUID,
			TotalCount: res.TotalCount,
			Items:      items,
		}, &transport.Meta{Page: &transport.PageMeta{
			Page: pg.Page, PageSize: pg.PageSize, Total: res.TotalCount, HasMore: int64(pg.Page*pg.PageSize) < res.TotalCount,
		}})
	case errors.Is(err, api.ErrTargetNotFound):
		h.writeErr(w, r, http.StatusNotFound, "relationships.target_not_found")
	case errors.Is(err, api.ErrPrivacyRestricted):
		h.writeErr(w, r, http.StatusForbidden, "relationships.privacy_restricted")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "relationships.service_unavailable")
	}
}

func (h Handlers) recommendPeople(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	limit := 0
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		n, err := strconv.Atoi(rawLimit)
		if err != nil || n < 1 || n > maxPeerRecommendLimit {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "relationships.invalid_query")
			return
		}
		limit = n
	}
	rows, err := h.Store.RecommendPeople(r.Context(), p.AccountID, limit)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "relationships.service_unavailable")
		return
	}
	out := make([]RecommendedPersonData, 0, len(rows))
	for _, row := range rows {
		out = append(out, toRecommendedData(row))
	}
	h.Responder.OK(w, r, out)
}
