package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/locales"
)

type Guard interface {
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type VoteRequest struct {
	Direction string `json:"direction"`
}

type VoteSummaryData struct {
	VideoUUID  string `json:"videoUuid"`
	VideoID    int64  `json:"videoId"`
	Upvotes    int64  `json:"upvotes"`
	Downvotes  int64  `json:"downvotes"`
	ViewerVote string `json:"viewerVote,omitempty"`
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
		{Method: http.MethodPut, Path: "/api/v1/videos/{videoRef}/vote", Handle: h.Guard.RequireActiveSession(h.vote)},
		{Method: http.MethodDelete, Path: "/api/v1/videos/{videoRef}/vote", Handle: h.Guard.RequireSession(h.removeVote)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "votes"
		rt.OperationName = rt.ID
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil)
}

func (h Handlers) vote(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "votes.invalid_ref")
		return
	}
	var in VoteRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	dir := strings.TrimSpace(in.Direction)
	if dir != api.DirectionUp && dir != api.DirectionDown {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "votes.invalid_direction")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "votes.rate_limited", nil)
		return
	}
	defer release()
	res, err := h.Store.Vote(r.Context(), ref, p.AccountID, p.UID, dir, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, VoteSummaryData{
			VideoUUID:  res.VideoUUID,
			VideoID:    res.VideoID,
			Upvotes:    res.Upvotes,
			Downvotes:  res.Downvotes,
			ViewerVote: res.ViewerVote,
		})
	case errors.Is(err, api.ErrVideoNotFound):
		h.writeErr(w, r, http.StatusNotFound, "votes.video_not_found")
	case errors.Is(err, api.ErrBlocked):
		h.writeErr(w, r, http.StatusForbidden, "votes.blocked")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "votes.service_unavailable")
	}
}

func (h Handlers) removeVote(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "votes.invalid_ref")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "votes.rate_limited", nil)
		return
	}
	defer release()
	err := h.Store.RemoveVote(r.Context(), ref, p.AccountID)
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrVideoNotFound):
		h.writeErr(w, r, http.StatusNotFound, "votes.video_not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "votes.service_unavailable")
	}
}
