package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/interactive/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/interactive/internal/graph"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/interactive/internal/locales"
)

// VideoAccessInfo structurally matches videos.access@1.0.0 without cross-leaf imports.
type VideoAccessInfo = struct {
	VideoUUID         string
	VideoID           int64
	ShortCode         string
	AuthorAccountID   string
	AuthorUID         int64
	CoCreatorIDs      []string
	Status            string
	Visibility        string
	AgeRating         string
	YouthPoolApproved bool
	DurationSeconds   float64
	PartIDs           []string
	PartLinks         map[string]string
	CommentPolicyMode string
	CommentMinDays    int
}

type VideoAccessReader interface {
	ResolveAccess(ctx context.Context, ref string) (VideoAccessInfo, bool, error)
	VerifyUnlockToken(ctx context.Context, videoUUID, token string) (bool, error)
}

type Following interface {
	IsFollowing(context.Context, string, string) (bool, error)
}

type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	CheckCompliance(w http.ResponseWriter, r *http.Request, principal *access.Principal, contentRating string, youthApproved bool) (access.ComplianceDecision, bool)
}

type Handlers struct {
	Store     api.Store
	Videos    VideoAccessReader
	Following Following
	Guard     Guard
	Responder transport.Responder
	Admission admission.Policy
	Clock     clock.Source
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoRef}/interactive-graph", Handle: h.Guard.Optional(h.getGraph)},
		{Method: http.MethodPut, Path: "/api/v1/videos/{videoRef}/interactive-graph", Handle: h.Guard.RequireActiveSession(h.putGraph)},
		{Method: http.MethodDelete, Path: "/api/v1/videos/{videoRef}/interactive-graph", Handle: h.Guard.RequireActiveSession(h.deleteGraph)},
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoRef}/interactive-graph/endings/{endingCode}/reach", Handle: h.Guard.RequireActiveSession(h.reachEnding)},
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoRef}/interactive-graph/stats", Handle: h.Guard.Optional(h.getStats)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "interactive"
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

func isCreator(info VideoAccessInfo, accountID string) bool {
	if accountID == "" {
		return false
	}
	return accountID == info.AuthorAccountID || slices.Contains(info.CoCreatorIDs, accountID)
}

func (h Handlers) resolveReadableVideo(w http.ResponseWriter, r *http.Request, viewer *access.Principal) (VideoAccessInfo, bool) {
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "interactive.invalid_ref")
		return VideoAccessInfo{}, false
	}
	info, found, err := h.Videos.ResolveAccess(r.Context(), ref)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "interactive.service_unavailable")
		return VideoAccessInfo{}, false
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "interactive.video_not_found")
		return VideoAccessInfo{}, false
	}
	if viewer != nil && isCreator(info, viewer.AccountID) {
		w.Header().Set("Cache-Control", "no-store")
		return info, true
	}
	if info.Status != "published" {
		h.writeErr(w, r, http.StatusNotFound, "interactive.video_not_found")
		return VideoAccessInfo{}, false
	}
	switch info.Visibility {
	case "", "public", "unlisted":
	case "private":
		h.writeErr(w, r, http.StatusForbidden, "interactive.private_video")
		return VideoAccessInfo{}, false
	case "followers_only":
		if viewer == nil || h.Following == nil {
			h.writeErr(w, r, http.StatusForbidden, "interactive.followers_only")
			return VideoAccessInfo{}, false
		}
		ok, fErr := h.Following.IsFollowing(r.Context(), viewer.AccountID, info.AuthorAccountID)
		if fErr != nil || !ok {
			h.writeErr(w, r, http.StatusForbidden, "interactive.followers_only")
			return VideoAccessInfo{}, false
		}
	case "password":
		tok := strings.TrimSpace(r.Header.Get("X-Video-Access-Token"))
		if tok == "" {
			h.writeErr(w, r, http.StatusForbidden, "interactive.password_required")
			return VideoAccessInfo{}, false
		}
		ok, vErr := h.Videos.VerifyUnlockToken(r.Context(), info.VideoUUID, tok)
		if vErr != nil || !ok {
			h.writeErr(w, r, http.StatusForbidden, "interactive.password_required")
			return VideoAccessInfo{}, false
		}
	default:
		h.writeErr(w, r, http.StatusForbidden, "interactive.private_video")
		return VideoAccessInfo{}, false
	}
	if h.Guard != nil {
		if _, allowed := h.Guard.CheckCompliance(w, r, viewer, info.AgeRating, info.YouthPoolApproved); !allowed {
			return VideoAccessInfo{}, false
		}
	}
	return info, true
}

func (h Handlers) getGraph(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	info, ok := h.resolveReadableVideo(w, r, viewer)
	if !ok {
		return
	}
	g, err := h.Store.GetGraph(r.Context(), info.VideoUUID)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "interactive.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "interactive.service_unavailable")
		return
	}
	h.Responder.OK(w, r, toGraphData(g))
}

func (h Handlers) putGraph(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "interactive.invalid_ref")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "interactive.rate_limited", nil)
		return
	}
	defer release()

	info, found, err := h.Videos.ResolveAccess(r.Context(), ref)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "interactive.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "interactive.video_not_found")
		return
	}
	if !isCreator(info, p.AccountID) {
		h.writeErr(w, r, http.StatusForbidden, "interactive.forbidden")
		return
	}
	var in PutGraphRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	nodes := make([]api.Node, 0, len(in.Nodes))
	for _, n := range in.Nodes {
		choices := make([]api.Choice, 0, len(n.Choices))
		for _, c := range n.Choices {
			choices = append(choices, api.Choice{
				ChoiceID:         c.ChoiceID,
				Label:            c.Label,
				TriggerAtSeconds: c.TriggerAtSeconds,
				DurationSeconds:  c.DurationSeconds,
				TargetNodeID:     c.TargetNodeID,
				ConditionExpr:    c.ConditionExpr,
			})
		}
		nodes = append(nodes, api.Node{
			NodeID:      n.NodeID,
			PartID:      n.PartID,
			Title:       n.Title,
			IsEnding:    n.IsEnding,
			EndingCode:  n.EndingCode,
			EndingTitle: n.EndingTitle,
			Choices:     choices,
		})
	}
	validated, err := graph.Validate(api.Graph{
		VideoUUID:   info.VideoUUID,
		EntryNodeID: in.EntryNodeID,
		Nodes:       nodes,
		UpdatedAt:   clock.Now(h.Clock).UnixMilli(),
	}, info.PartIDs)
	if err != nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "interactive.invalid_graph")
		return
	}
	saved, err := h.Store.UpsertGraph(r.Context(), validated)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "interactive.service_unavailable")
		return
	}
	h.Responder.OK(w, r, toGraphData(saved))
}

func (h Handlers) deleteGraph(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "interactive.invalid_ref")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "interactive.rate_limited", nil)
		return
	}
	defer release()

	info, found, err := h.Videos.ResolveAccess(r.Context(), ref)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "interactive.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "interactive.video_not_found")
		return
	}
	if !isCreator(info, p.AccountID) {
		h.writeErr(w, r, http.StatusForbidden, "interactive.forbidden")
		return
	}
	err = h.Store.DeleteGraph(r.Context(), info.VideoUUID)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "interactive.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "interactive.service_unavailable")
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) reachEnding(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	endingCode := strings.TrimSpace(r.PathValue("endingCode"))
	if endingCode == "" || len(endingCode) > graph.MaxIDRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "interactive.invalid_input")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "interactive.rate_limited", nil)
		return
	}
	defer release()

	info, ok := h.resolveReadableVideo(w, r, &p)
	if !ok {
		return
	}
	res, err := h.Store.RecordEndingReach(r.Context(), info.VideoUUID, p.AccountID, endingCode, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.OK(w, r, ReachEndingData{
			VideoUUID:    res.VideoUUID,
			EndingCode:   res.EndingCode,
			NewlyReached: res.NewlyReached,
			ReachCount:   res.ReachCount,
			ReachedAt:    formatMillis(res.ReachedAt),
		})
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "interactive.not_found")
	case errors.Is(err, api.ErrEndingNotFound):
		h.writeErr(w, r, http.StatusNotFound, "interactive.ending_not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "interactive.service_unavailable")
	}
}

func (h Handlers) getStats(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	info, ok := h.resolveReadableVideo(w, r, viewer)
	if !ok {
		return
	}
	viewerID := ""
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	stats, err := h.Store.GetStats(r.Context(), info.VideoUUID, viewerID)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "interactive.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "interactive.service_unavailable")
		return
	}
	endings := make([]EndingStatData, 0, len(stats.Endings))
	for _, e := range stats.Endings {
		endings = append(endings, EndingStatData{
			EndingCode:  e.EndingCode,
			EndingTitle: e.EndingTitle,
			ReachCount:  e.ReachCount,
			Percentage:  e.Percentage,
		})
	}
	reached := stats.ViewerReachedEndings
	if reached == nil {
		reached = []string{}
	}
	h.Responder.OK(w, r, GraphStatsData{
		VideoUUID:            stats.VideoUUID,
		TotalReaches:         stats.TotalReaches,
		Endings:              endings,
		ViewerReachedEndings: reached,
	})
}
