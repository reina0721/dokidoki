package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/locales"
)

type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type ProfileCard = struct {
	AccountID string
	UID       int64
	Username  string
	Nickname  string
	Avatar    string
	Signature string
	Gender    string
}

type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

type RuleSet = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}

type ContentPolicy interface {
	ForAccount(context.Context, string) (RuleSet, error)
}

type BlockRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

type Following interface {
	IsFollowing(context.Context, string, string) (bool, error)
}

type WatchRecorder interface {
	RecordWatch(ctx context.Context, accountID string, uid, videoID int64, now time.Time) error
	RecordHistory(ctx context.Context, accountID string, uid, videoID int64, now time.Time) error
}

type VoteSummary interface {
	Summary(ctx context.Context, videoUUID, viewerAccountID string) (upvotes, downvotes int64, viewerVote string, err error)
}

type SearchQuery = struct{ Keyword string }
type SearchCandidates = struct{ IDs []int64 }
type CandidateReader interface {
	Enabled() bool
	Candidates(context.Context, SearchQuery) (SearchCandidates, error)
}

type CoverSigner interface {
	VideoCover(context.Context, int64) (string, string, error)
}

type StreamRequest = struct {
	ByteCount *int64
	Metadata  string
}

type StreamReserver interface {
	ReserveFor(context.Context, int64, StreamRequest) (string, error)
}

type Handlers struct {
	Store     api.Store
	Profiles  ProfileCards
	Blocking  ContentPolicy
	Relations BlockRelations
	Following Following
	History   WatchRecorder
	Votes     VoteSummary
	Search    CandidateReader
	Covers    CoverSigner
	Streams   StreamReserver
	Guard     Guard
	Responder transport.Responder
	Audit     audit.Recorder
	Admission admission.Policy
	Clock     clock.Source
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/videos", Handle: h.Guard.Optional(h.listVideos)},
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoRef}", Handle: h.Guard.Optional(h.getVideo)},
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoRef}/views", Handle: h.Guard.Optional(h.recordView)},
		{Method: http.MethodPost, Path: "/api/v1/videos", Handle: h.Guard.RequireSession(h.createDraft)},
		{Method: http.MethodDelete, Path: "/api/v1/videos/{videoUuid}", Handle: h.Guard.RequireSession(h.deleteOwned)},
		{Method: http.MethodPost, Path: "/api/v1/videos/upload-sessions", Handle: h.Guard.RequireSession(h.createUploadSession)},
		{Method: http.MethodPost, Path: "/api/v1/videos/cover-upload-sessions", Handle: h.Guard.RequireSession(h.createCoverSession)},
		{Method: http.MethodGet, Path: "/api/v1/admin/videos/pending", Permission: "admin.videos.moderate", Handle: h.Guard.RequirePermission("admin.videos.moderate", h.adminListPending)},
		{Method: http.MethodPost, Path: "/api/v1/admin/videos/{videoUuid}/approve", Permission: "admin.videos.moderate", Handle: h.Guard.RequirePermission("admin.videos.moderate", h.adminApprove)},
		{Method: http.MethodDelete, Path: "/api/v1/admin/videos/{videoUuid}", Permission: "admin.videos.moderate", Handle: h.Guard.RequirePermission("admin.videos.moderate", h.adminDelete)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "videos"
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

func (h Handlers) listVideos(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, []string{"uploadedAt", "watchedCount"}, "uploadedAt", "desc")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_pagination", errs...)
		return
	}
	q := api.ListQuery{Page: pg.Page, PageSize: pg.PageSize, SortBy: pg.SortBy, SortOrder: pg.SortOrder}
	if rawAuthor := strings.TrimSpace(r.URL.Query().Get("authorUid")); rawAuthor != "" {
		uid, err := strconv.ParseInt(rawAuthor, 10, 64)
		if err != nil || uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		q.AuthorUID = &uid
	}
	if rawTags := strings.TrimSpace(r.URL.Query().Get("tagIds")); rawTags != "" {
		for _, part := range strings.Split(rawTags, ",") {
			id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
			if err != nil || id <= 0 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
				return
			}
			q.TagIDs = append(q.TagIDs, id)
		}
	}
	if kw := strings.TrimSpace(r.URL.Query().Get("query")); kw != "" {
		if utf8.RuneCountInString(kw) > 100 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		if h.Search != nil && h.Search.Enabled() {
			cands, err := h.Search.Candidates(r.Context(), SearchQuery{Keyword: kw})
			if err != nil {
				h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
				return
			}
			q.CandidateIDs = cands.IDs
			if q.CandidateIDs == nil {
				q.CandidateIDs = []int64{}
			}
		}
	}
	if viewer != nil && h.Blocking != nil {
		if rules, err := h.Blocking.ForAccount(r.Context(), viewer.AccountID); err == nil {
			for _, a := range rules.Authors {
				if a != nil && *a != "" {
					q.BlockedAuthors = append(q.BlockedAuthors, *a)
				}
			}
			for _, tid := range rules.Tags {
				if tid > 0 {
					q.BlockedTags = append(q.BlockedTags, int64(tid))
				}
			}
		}
	}
	rows, total, err := h.Store.ListPublished(r.Context(), q)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	out := h.hydrateList(r.Context(), rows)
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) hydrateList(ctx context.Context, rows []api.Video) []VideoData {
	var authorIDs []string
	for _, r := range rows {
		if r.AuthorAccountID != "" {
			authorIDs = append(authorIDs, r.AuthorAccountID)
		}
	}
	var cards map[string]ProfileCard
	if h.Profiles != nil && len(authorIDs) > 0 {
		if c, err := h.Profiles.BatchByAccountIDs(ctx, authorIDs); err == nil {
			cards = c
		}
	}
	out := make([]VideoData, 0, len(rows))
	for _, row := range rows {
		var pc *ProfileCard
		if c, ok := cards[row.AuthorAccountID]; ok {
			copyC := c
			pc = &copyC
		}
		out = append(out, toVideoData(row, pc))
	}
	return out
}

// getVideo is a PURE READ endpoint — zero watch/history write side effects!
func (h Handlers) getVideo(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	v, err := h.Store.GetByRef(r.Context(), ref, false)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	var author *ProfileCard
	if h.Profiles != nil && v.AuthorAccountID != "" {
		if cards, e := h.Profiles.BatchByAccountIDs(r.Context(), []string{v.AuthorAccountID}); e == nil {
			if c, ok := cards[v.AuthorAccountID]; ok {
				author = &c
			}
		}
	}
	dto := toVideoData(v, author)
	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	if h.Votes != nil {
		if up, down, vVote, e := h.Votes.Summary(r.Context(), v.VideoUUID, viewerID); e == nil {
			dto.Votes = &VoteSummaryData{Upvotes: up, Downvotes: down, ViewerVote: vVote}
		}
	}
	if viewerID != "" && v.AuthorAccountID != "" && viewerID != v.AuthorAccountID {
		if h.Following != nil {
			if ok, e := h.Following.IsFollowing(r.Context(), viewerID, v.AuthorAccountID); e == nil {
				dto.IsFollowing = ok
			}
		}
		if h.Relations != nil {
			if blocked, byOther, _, e := h.Relations.BlockRelations(r.Context(), viewerID, v.AuthorAccountID, v.AuthorUID); e == nil {
				dto.IsBlocked = blocked || byOther
			}
		}
	}
	h.Responder.OK(w, r, dto)
}

// recordView explicitly records a watch/history event (separated from pure GET).
func (h Handlers) recordView(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	res, found, err := h.Store.Resolve(r.Context(), ref)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	if !found || !res.Published {
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
		return
	}
	if viewer != nil && h.History != nil {
		now := clock.Now(h.Clock)
		_ = h.History.RecordWatch(r.Context(), viewer.AccountID, viewer.UID, res.VideoID, now)
		_ = h.History.RecordHistory(r.Context(), viewer.AccountID, viewer.UID, res.VideoID, now)
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) createDraft(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	var in CreateVideoRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	title := strings.TrimSpace(in.Title)
	desc := strings.TrimSpace(in.Description)
	if title == "" || utf8.RuneCountInString(title) > 120 || utf8.RuneCountInString(desc) > 5000 || in.Duration <= 0 || len(in.Parts) == 0 || len(in.Parts) > 100 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	parts := make([]api.VideoPart, 0, len(in.Parts))
	for i, part := range in.Parts {
		pt := strings.TrimSpace(part.Title)
		pl := strings.TrimSpace(part.Link)
		if pt == "" || pl == "" || utf8.RuneCountInString(pt) > 120 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
			return
		}
		parts = append(parts, api.VideoPart{PartID: i + 1, Title: pt, Link: pl, Duration: part.Duration})
	}
	release, allowed := admission.Begin(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeErr(w, r, http.StatusTooManyRequests, "videos.rate_limited")
		return
	}
	defer release()
	saved, err := h.Store.CreateDraft(r.Context(), api.CreateDraftInput{
		AuthorAccountID: p.AccountID,
		AuthorUID:       p.UID,
		Title:           title,
		Description:     desc,
		Cover:           strings.TrimSpace(in.Cover),
		Category:        strings.TrimSpace(in.Category),
		Copyright:       strings.TrimSpace(in.Copyright),
		OriginalAuthor:  strings.TrimSpace(in.OriginalAuthor),
		OriginalLink:    strings.TrimSpace(in.OriginalLink),
		Duration:        in.Duration,
		TagIDs:          in.TagIDs,
		Parts:           parts,
		Now:             clock.Now(h.Clock).UnixMilli(),
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	h.Responder.Created(w, r, toVideoData(saved, nil))
}

func (h Handlers) deleteOwned(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	vidUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	if vidUUID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	_, err := h.Store.DeleteByUUID(r.Context(), vidUUID, p.AccountID, false, clock.Now(h.Clock).UnixMilli())
	switch {
	case err == nil:
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "videos.forbidden")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
	}
}

func (h Handlers) createUploadSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Streams == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.upload_unavailable")
		return
	}
	var in CreateUploadSessionRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if in.FileSizeBytes <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_input")
		return
	}
	release, allowed := admission.BeginSigning(r.Context(), h.Admission, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeErr(w, r, http.StatusTooManyRequests, "videos.rate_limited")
		return
	}
	defer release()
	size := in.FileSizeBytes
	dest, err := h.Streams.ReserveFor(r.Context(), p.UID, StreamRequest{ByteCount: &size, Metadata: in.Metadata})
	if err != nil || dest == "" {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.upload_unavailable")
		return
	}
	w.Header().Set("Location", dest)
	expires := clock.Now(h.Clock).UTC().Add(3600 * time.Second).Format(time.RFC3339)
	h.Responder.Created(w, r, UploadGrantData{UploadURL: dest, ExpiresAt: expires})
}

func (h Handlers) createCoverSession(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Covers == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.upload_unavailable")
		return
	}
	release, allowed := admission.BeginSigning(r.Context(), h.Admission, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeErr(w, r, http.StatusTooManyRequests, "videos.rate_limited")
		return
	}
	defer release()
	url, key, err := h.Covers.VideoCover(r.Context(), p.UID)
	if err != nil || url == "" || key == "" {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.upload_unavailable")
		return
	}
	expires := clock.Now(h.Clock).UTC().Add(660 * time.Second).Format(time.RFC3339)
	h.Responder.Created(w, r, UploadGrantData{UploadURL: url, AssetKey: key, ExpiresAt: expires})
}

func (h Handlers) adminListPending(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListPending(r.Context(), pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	out := h.hydrateList(r.Context(), rows)
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) adminApprove(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	vidUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	if vidUUID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	var in ApproveVideoRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &in) {
			return
		}
	} else if r.Body != nil {
		_, _ = io.Copy(io.Discard, r.Body)
	}
	saved, err := h.Store.ApproveDraft(r.Context(), api.ApproveInput{
		VideoUUID:     vidUUID,
		AssignVideoID: in.AssignVideoID,
		EditorID:      p.AccountID,
		Now:           clock.Now(h.Clock).UnixMilli(),
	})
	event := audit.Event{Action: audit.Define("videos.admin.approve"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("video", vidUUID), Outcome: audit.Succeeded}
	switch {
	case err == nil:
		audit.Emit(r.Context(), h.Audit, event)
		h.Responder.OK(w, r, toVideoData(saved, nil))
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
	case errors.Is(err, api.ErrAlreadyPublished):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "videos.already_published")
	case errors.Is(err, api.ErrVideoIDTaken):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "videos.video_id_taken")
	case errors.Is(err, api.ErrInvalidVideoID):
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_video_id")
	default:
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
	}
}

func (h Handlers) adminDelete(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	vidUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	if vidUUID == "" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "videos.invalid_ref")
		return
	}
	_, err := h.Store.DeleteByUUID(r.Context(), vidUUID, p.AccountID, true, clock.Now(h.Clock).UnixMilli())
	event := audit.Event{Action: audit.Define("videos.admin.delete"), Actor: audit.UUID(p.AccountID), Object: audit.Ref("video", vidUUID), Outcome: audit.Succeeded}
	if errors.Is(err, api.ErrNotFound) {
		event.Outcome = audit.Denied
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "videos.not_found")
		return
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "videos.service_unavailable")
		return
	}
	audit.Emit(r.Context(), h.Audit, event)
	h.Responder.NoContent(w, r)
}
