package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/internal/codec"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/internal/worker"
)

const (
	subtitlePresignTTL      = 2 * time.Hour
	maxSubtitleJSONBodySize = codec.MaxBytes + (512 << 10) // 5 MiB content + JSON escaping/metadata overhead.
	permModerateSubtitles   = "admin.subtitles.moderate"
)

var (
	auditDeleteSubtitle    = audit.Define("subtitles.delete")
	auditApproveSubmission = audit.Define("subtitles.submission.approve")
	auditRejectSubmission  = audit.Define("subtitles.submission.reject")
	auditTriggerASR        = audit.Define("subtitles.asr.trigger")
)

type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	CheckCompliance(w http.ResponseWriter, r *http.Request, principal *access.Principal, contentRating string, youthApproved bool) (access.ComplianceDecision, bool)
}

// VideoAccessInfo matches videos.access@1.0.0 via unnamed struct alias (zero cross-leaf Go import).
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

type BlockRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

type Following interface {
	IsFollowing(context.Context, string, string) (bool, error)
}

type PermissionChecker interface {
	AllowedPermission(context.Context, access.Principal, string) (bool, error)
}

type Handlers struct {
	Store       api.Store
	Videos      VideoAccessReader
	Objects     objectstore.Store
	Enqueuer    jobs.Enqueuer
	Guard       Guard
	Responder   transport.Responder
	Blocking    BlockRelations
	Following   Following
	Permissions PermissionChecker
	Admission   admission.Policy
	Audit       audit.Recorder
	Clock       clock.Source
	Random      io.Reader
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoRef}/parts/{partId}/subtitles", Handle: h.Guard.Optional(h.listSubtitles)},
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoRef}/parts/{partId}/subtitles", Handle: h.Guard.RequireActiveSession(h.uploadSubtitle)},
		{Method: http.MethodDelete, Path: "/api/v1/videos/{videoRef}/subtitles/{subtitleId}", Handle: h.Guard.RequireActiveSession(h.deleteSubtitle)},
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoRef}/parts/{partId}/subtitle-submissions", Handle: h.Guard.RequireActiveSession(h.submitSubtitle)},
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoUuid}/subtitle-submissions", Handle: h.Guard.RequireSession(h.listSubmissions)},
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoUuid}/subtitle-submissions/{submissionId}/approve", Handle: h.Guard.RequireActiveSession(h.approveSubmission)},
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoUuid}/subtitle-submissions/{submissionId}/reject", Handle: h.Guard.RequireActiveSession(h.rejectSubmission)},
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoUuid}/parts/{partId}/asr-subtitles", Handle: h.Guard.RequireActiveSession(h.triggerASR)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "subtitles"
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

func isValidPartID(partID string) bool {
	if partID == "" || utf8.RuneCountInString(partID) > 64 {
		return false
	}
	if strings.ContainsAny(partID, "/\\?#\x00\r\n") || partID == "." || partID == ".." {
		return false
	}
	return true
}

func isOwnerOrCoCreator(info VideoAccessInfo, accountID string) bool {
	if accountID == "" {
		return false
	}
	return info.AuthorAccountID == accountID || slices.Contains(info.CoCreatorIDs, accountID)
}

func sanitizeKeySegment(raw string) string {
	return strings.NewReplacer("/", "-", "\\", "-", "?", "-", "#", "-", "..", "-").Replace(strings.TrimSpace(raw))
}

func contentTypeForFormat(format string) string {
	switch format {
	case api.FormatASS:
		return "text/x-ssa; charset=utf-8"
	case api.FormatSRT:
		return "application/x-subrip; charset=utf-8"
	default:
		return "text/vtt; charset=utf-8"
	}
}

func (h Handlers) decodeSubtitleJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil {
		h.writeErr(w, r, http.StatusBadRequest, "subtitles.invalid_input")
		return false
	}
	limited := http.MaxBytesReader(w, r.Body, maxSubtitleJSONBodySize)
	dec := json.NewDecoder(limited)
	dec.DisallowUnknownFields()
	err := dec.Decode(dst)
	if err == nil {
		var trailing json.RawMessage
		err = dec.Decode(&trailing)
		if errors.Is(err, io.EOF) {
			return true
		}
		if err == nil {
			err = errors.New("trailing JSON content")
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		h.writeErr(w, r, http.StatusRequestEntityTooLarge, "subtitles.payload_too_large")
		return false
	}
	h.writeErr(w, r, http.StatusBadRequest, "subtitles.invalid_input")
	return false
}

func (h Handlers) resolveVideo(w http.ResponseWriter, r *http.Request, ref string) (VideoAccessInfo, bool) {
	if ref == "" || utf8.RuneCountInString(ref) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_ref")
		return VideoAccessInfo{}, false
	}
	if h.Videos == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return VideoAccessInfo{}, false
	}
	info, found, err := h.Videos.ResolveAccess(r.Context(), ref)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return VideoAccessInfo{}, false
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "subtitles.video_not_found")
		return VideoAccessInfo{}, false
	}
	return info, true
}

func (h Handlers) requireOwnerVideo(w http.ResponseWriter, r *http.Request, ref string, p access.Principal) (VideoAccessInfo, bool) {
	info, ok := h.resolveVideo(w, r, ref)
	if !ok {
		return VideoAccessInfo{}, false
	}
	if !isOwnerOrCoCreator(info, p.AccountID) {
		h.writeErr(w, r, http.StatusForbidden, "subtitles.forbidden")
		return VideoAccessInfo{}, false
	}
	return info, true
}

func (h Handlers) requireViewerVideo(w http.ResponseWriter, r *http.Request, ref string, viewer *access.Principal) (VideoAccessInfo, bool) {
	info, ok := h.resolveVideo(w, r, ref)
	if !ok {
		return VideoAccessInfo{}, false
	}
	isOwner := viewer != nil && isOwnerOrCoCreator(info, viewer.AccountID)
	if !isOwner {
		if info.Status != "published" {
			h.writeErr(w, r, http.StatusNotFound, "subtitles.video_not_found")
			return VideoAccessInfo{}, false
		}
		switch info.Visibility {
		case "", "public", "unlisted":
		case "private":
			h.writeErr(w, r, http.StatusForbidden, "subtitles.video_access_denied")
			return VideoAccessInfo{}, false
		case "followers_only":
			if viewer == nil || h.Following == nil {
				h.writeErr(w, r, http.StatusForbidden, "subtitles.video_access_denied")
				return VideoAccessInfo{}, false
			}
			following, err := h.Following.IsFollowing(r.Context(), viewer.AccountID, info.AuthorAccountID)
			if err != nil {
				h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
				return VideoAccessInfo{}, false
			}
			if !following {
				h.writeErr(w, r, http.StatusForbidden, "subtitles.video_access_denied")
				return VideoAccessInfo{}, false
			}
		case "password":
			token := strings.TrimSpace(r.Header.Get("X-Video-Access-Token"))
			if token == "" {
				h.writeErr(w, r, http.StatusForbidden, "subtitles.video_access_denied")
				return VideoAccessInfo{}, false
			}
			unlocked, err := h.Videos.VerifyUnlockToken(r.Context(), info.VideoUUID, token)
			if err != nil {
				h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
				return VideoAccessInfo{}, false
			}
			if !unlocked {
				h.writeErr(w, r, http.StatusForbidden, "subtitles.video_access_denied")
				return VideoAccessInfo{}, false
			}
		default:
			h.writeErr(w, r, http.StatusForbidden, "subtitles.video_access_denied")
			return VideoAccessInfo{}, false
		}
		if _, allowed := h.Guard.CheckCompliance(w, r, viewer, info.AgeRating, info.YouthPoolApproved); !allowed {
			return VideoAccessInfo{}, false
		}
	}
	return info, true
}

func (h Handlers) presignTrackURLs(ctx context.Context, rawKey, vttKey string) (string, string, error) {
	if h.Objects == nil {
		return "", "", objectstore.ErrUnavailable
	}
	var rawURL, vttURL string
	if rawKey != "" {
		g, err := h.Objects.PresignGet(ctx, objectstore.PresignInput{Key: rawKey, Expires: subtitlePresignTTL})
		if err != nil {
			return "", "", err
		}
		rawURL = g.URL
	}
	if vttKey == rawKey {
		vttURL = rawURL
	} else if vttKey != "" {
		g, err := h.Objects.PresignGet(ctx, objectstore.PresignInput{
			Key:         vttKey,
			Expires:     subtitlePresignTTL,
			ContentType: "text/vtt; charset=utf-8",
		})
		if err != nil {
			return "", "", err
		}
		vttURL = g.URL
	}
	return rawURL, vttURL, nil
}

func (h Handlers) uploadSubtitleObjects(ctx context.Context, videoUUID, partID, id string, parsed codec.ParsedSubtitle) (rawKey, vttKey string, err error) {
	if h.Objects == nil {
		return "", "", objectstore.ErrUnavailable
	}
	safeUUID := sanitizeKeySegment(videoUUID)
	safePart := sanitizeKeySegment(partID)
	vttKey = fmt.Sprintf("subtitles/%s/%s/%s.vtt", safeUUID, safePart, id)
	if !objectstore.ValidObjectKey(vttKey) {
		return "", "", objectstore.ErrInvalidKey
	}
	if _, err := h.Objects.PutObject(ctx, objectstore.PutInput{
		Key:          vttKey,
		Body:         bytes.NewReader(parsed.VTTBytes),
		Size:         int64(len(parsed.VTTBytes)),
		ContentType:  "text/vtt; charset=utf-8",
		CacheControl: "public, max-age=31536000, immutable",
	}); err != nil {
		return "", "", err
	}
	if parsed.Format == api.FormatVTT {
		return vttKey, vttKey, nil
	}
	rawKey = fmt.Sprintf("subtitles/%s/%s/%s.%s", safeUUID, safePart, id, parsed.Format)
	if !objectstore.ValidObjectKey(rawKey) {
		return "", "", objectstore.ErrInvalidKey
	}
	if _, err := h.Objects.PutObject(ctx, objectstore.PutInput{
		Key:          rawKey,
		Body:         bytes.NewReader(parsed.RawBytes),
		Size:         int64(len(parsed.RawBytes)),
		ContentType:  contentTypeForFormat(parsed.Format),
		CacheControl: "public, max-age=31536000, immutable",
	}); err != nil {
		// Clean up already uploaded VTT object on raw upload failure to prevent orphans.
		_ = h.Objects.DeleteObject(ctx, vttKey)
		return "", "", err
	}
	return rawKey, vttKey, nil
}

func (h Handlers) listSubtitles(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	partID := strings.TrimSpace(r.PathValue("partId"))
	if !isValidPartID(partID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_part")
		return
	}
	info, ok := h.requireViewerVideo(w, r, ref, viewer)
	if !ok {
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}
	rows, err := h.Store.ListSubtitles(r.Context(), info.VideoUUID, partID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}
	out := make([]SubtitleData, 0, len(rows))
	for _, row := range rows {
		rawURL, vttURL, signErr := h.presignTrackURLs(r.Context(), row.RawObjectKey, row.VTTObjectKey)
		if signErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
			return
		}
		out = append(out, toSubtitleData(row, rawURL, vttURL))
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) uploadSubtitle(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	partID := strings.TrimSpace(r.PathValue("partId"))
	if !isValidPartID(partID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_part")
		return
	}
	info, ok := h.requireOwnerVideo(w, r, ref, p)
	if !ok {
		return
	}

	var in UploadSubtitleRequest
	if !h.decodeSubtitleJSON(w, r, &in) {
		return
	}
	lang := strings.TrimSpace(in.Language)
	label := strings.TrimSpace(in.Label)
	if !codec.ValidLanguage(lang) || label == "" || utf8.RuneCountInString(label) > 64 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_input")
		return
	}
	parsed, parseErr := codec.ParseAndConvert(in.Format, []byte(in.Content))
	if parseErr != nil {
		if errors.Is(parseErr, codec.ErrTooLarge) {
			h.writeErr(w, r, http.StatusRequestEntityTooLarge, "subtitles.payload_too_large")
			return
		}
		if errors.Is(parseErr, codec.ErrUnsupportedFormat) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_input")
			return
		}
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_subtitle")
		return
	}

	if h.Store == nil || h.Objects == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "subtitles.rate_limited", nil)
		return
	}
	defer release()

	now := clock.Now(h.Clock).UTC()
	nowMillis := now.UnixMilli()
	subtitleID, err := entropy.UUIDv7At(entropy.Reader(h.Random), now)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}

	rawKey, vttKey, err := h.uploadSubtitleObjects(r.Context(), info.VideoUUID, partID, subtitleID, parsed)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}

	sub := api.Subtitle{
		SubtitleID:           subtitleID,
		VideoUUID:            info.VideoUUID,
		PartID:               partID,
		Language:             lang,
		Label:                label,
		Format:               parsed.Format,
		Source:               api.SourceAuthor,
		ContributorAccountID: p.AccountID,
		ContributorUID:       p.UID,
		RawObjectKey:         rawKey,
		VTTObjectKey:         vttKey,
		CueCount:             parsed.CueCount,
		CreatedAt:            nowMillis,
		UpdatedAt:            nowMillis,
	}
	if err := h.Store.CreateSubtitle(r.Context(), sub); err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}

	rawURL, vttURL, signErr := h.presignTrackURLs(r.Context(), rawKey, vttKey)
	if signErr != nil {
		rawURL, vttURL = "", ""
	}
	h.Responder.Created(w, r, toSubtitleData(sub, rawURL, vttURL))
}

func (h Handlers) deleteSubtitle(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	subtitleID := strings.TrimSpace(r.PathValue("subtitleId"))
	if subtitleID == "" || utf8.RuneCountInString(subtitleID) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_input")
		return
	}
	info, ok := h.resolveVideo(w, r, ref)
	if !ok {
		return
	}

	authorized := isOwnerOrCoCreator(info, p.AccountID)
	if !authorized && h.Permissions != nil {
		allowed, permErr := h.Permissions.AllowedPermission(r.Context(), p, permModerateSubtitles)
		if permErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
			return
		}
		authorized = allowed
	}
	if !authorized {
		h.writeErr(w, r, http.StatusForbidden, "subtitles.forbidden")
		return
	}

	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "subtitles.rate_limited", nil)
		return
	}
	defer release()

	deleted, found, err := h.Store.DeleteSubtitle(r.Context(), info.VideoUUID, subtitleID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "subtitles.not_found")
		return
	}

	// Best-effort object cleanup; asset inventory GC also sweeps unreferenced files.
	if h.Objects != nil {
		if deleted.RawObjectKey != "" {
			_ = h.Objects.DeleteObject(r.Context(), deleted.RawObjectKey) // Best-effort cleanup after DB delete; GC sweeps leftovers.
		}
		if deleted.VTTObjectKey != "" && deleted.VTTObjectKey != deleted.RawObjectKey {
			_ = h.Objects.DeleteObject(r.Context(), deleted.VTTObjectKey) // Best-effort cleanup after DB delete; GC sweeps leftovers.
		}
	}

	_ = audit.Emit(r.Context(), h.Audit, audit.Event{ // Best-effort audit emission after durable subtitle deletion.
		Action:  auditDeleteSubtitle,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("subtitle", deleted.SubtitleID),
		Outcome: audit.Succeeded,
	})
	h.Responder.NoContent(w, r)
}

func (h Handlers) submitSubtitle(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	partID := strings.TrimSpace(r.PathValue("partId"))
	if !isValidPartID(partID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_part")
		return
	}
	viewer := p
	info, ok := h.requireViewerVideo(w, r, ref, &viewer)
	if !ok {
		return
	}

	// Enforce creator/contributor block relations before accepting crowd-sourced subtitle submissions.
	if h.Blocking != nil && info.AuthorAccountID != "" && info.AuthorAccountID != p.AccountID {
		blocked, byOther, _, bErr := h.Blocking.BlockRelations(r.Context(), p.AccountID, info.AuthorAccountID, info.AuthorUID)
		if bErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
			return
		}
		if blocked || byOther {
			h.writeErr(w, r, http.StatusForbidden, "subtitles.blocked")
			return
		}
	}

	var in SubmitSubtitleRequest
	if !h.decodeSubtitleJSON(w, r, &in) {
		return
	}
	lang := strings.TrimSpace(in.Language)
	label := strings.TrimSpace(in.Label)
	note := strings.TrimSpace(in.Note)
	if !codec.ValidLanguage(lang) || label == "" || utf8.RuneCountInString(label) > 64 || utf8.RuneCountInString(note) > 500 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_input")
		return
	}
	parsed, parseErr := codec.ParseAndConvert(in.Format, []byte(in.Content))
	if parseErr != nil {
		if errors.Is(parseErr, codec.ErrTooLarge) {
			h.writeErr(w, r, http.StatusRequestEntityTooLarge, "subtitles.payload_too_large")
			return
		}
		if errors.Is(parseErr, codec.ErrUnsupportedFormat) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_input")
			return
		}
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_subtitle")
		return
	}

	if h.Store == nil || h.Objects == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "subtitles.rate_limited", nil)
		return
	}
	defer release()

	now := clock.Now(h.Clock).UTC()
	nowMillis := now.UnixMilli()
	submID, err := entropy.UUIDv7At(entropy.Reader(h.Random), now)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}

	rawKey, vttKey, err := h.uploadSubtitleObjects(r.Context(), info.VideoUUID, partID, "subm-"+submID, parsed)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}

	subm := api.Submission{
		SubmissionID:         submID,
		VideoUUID:            info.VideoUUID,
		PartID:               partID,
		Language:             lang,
		Label:                label,
		Format:               parsed.Format,
		ContributorAccountID: p.AccountID,
		ContributorUID:       p.UID,
		RawObjectKey:         rawKey,
		VTTObjectKey:         vttKey,
		CueCount:             parsed.CueCount,
		Note:                 note,
		Status:               api.SubmissionPending,
		CreatedAt:            nowMillis,
	}
	if err := h.Store.CreateSubmission(r.Context(), subm); err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}

	rawURL, vttURL, signErr := h.presignTrackURLs(r.Context(), rawKey, vttKey)
	if signErr != nil {
		rawURL, vttURL = "", ""
	}
	h.Responder.Created(w, r, toSubmissionData(subm, rawURL, vttURL))
}

func (h Handlers) listSubmissions(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	videoUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	info, ok := h.requireOwnerVideo(w, r, videoUUID, p)
	if !ok {
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_pagination", errs...)
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status == "" {
		status = "all"
	}
	switch status {
	case "all", api.SubmissionPending, api.SubmissionApproved, api.SubmissionRejected:
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_input")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListSubmissions(r.Context(), info.VideoUUID, status, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}
	out := make([]SubmissionData, 0, len(rows))
	for _, row := range rows {
		rawURL, vttURL, signErr := h.presignTrackURLs(r.Context(), row.RawObjectKey, row.VTTObjectKey)
		if signErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
			return
		}
		out = append(out, toSubmissionData(row, rawURL, vttURL))
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) approveSubmission(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	videoUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	submissionID := strings.TrimSpace(r.PathValue("submissionId"))
	if submissionID == "" || utf8.RuneCountInString(submissionID) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_input")
		return
	}
	info, ok := h.requireOwnerVideo(w, r, videoUUID, p)
	if !ok {
		return
	}
	var in ReviewSubmissionRequest
	if r.ContentLength != 0 && r.Body != nil {
		if !h.Responder.Decode(w, r, &in) {
			return
		}
	}
	reviewNote := strings.TrimSpace(in.ReviewNote)
	if utf8.RuneCountInString(reviewNote) > 500 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_input")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "subtitles.rate_limited", nil)
		return
	}
	defer release()

	now := clock.Now(h.Clock).UTC()
	newSubID, err := entropy.UUIDv7At(entropy.Reader(h.Random), now)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}

	subm, promoted, err := h.Store.ApproveSubmission(r.Context(), api.ApproveInput{
		SubmissionID:      submissionID,
		VideoUUID:         info.VideoUUID,
		NewSubtitleID:     newSubID,
		ReviewerAccountID: p.AccountID,
		ReviewNote:        reviewNote,
		Now:               now.UnixMilli(),
	})
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "subtitles.submission_not_found")
		return
	case errors.Is(err, api.ErrSubmissionNotPending):
		h.writeErr(w, r, http.StatusConflict, "subtitles.submission_not_pending")
		return
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}

	_ = audit.Emit(r.Context(), h.Audit, audit.Event{ // Best-effort audit emission after transactional submission promotion.
		Action:  auditApproveSubmission,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("subtitle_submission", subm.SubmissionID),
		Outcome: audit.Succeeded,
	})

	rawURL, vttURL, signErr := h.presignTrackURLs(r.Context(), promoted.RawObjectKey, promoted.VTTObjectKey)
	if signErr != nil {
		rawURL, vttURL = "", ""
	}
	h.Responder.OK(w, r, ApproveSubmissionData{
		Submission: toSubmissionData(subm, rawURL, vttURL),
		Subtitle:   toSubtitleData(promoted, rawURL, vttURL),
	})
}

func (h Handlers) rejectSubmission(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	videoUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	submissionID := strings.TrimSpace(r.PathValue("submissionId"))
	if submissionID == "" || utf8.RuneCountInString(submissionID) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_input")
		return
	}
	info, ok := h.requireOwnerVideo(w, r, videoUUID, p)
	if !ok {
		return
	}
	var in ReviewSubmissionRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	reviewNote := strings.TrimSpace(in.ReviewNote)
	if utf8.RuneCountInString(reviewNote) > 500 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_input")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "subtitles.rate_limited", nil)
		return
	}
	defer release()

	subm, err := h.Store.RejectSubmission(r.Context(), api.RejectInput{
		SubmissionID:      submissionID,
		VideoUUID:         info.VideoUUID,
		ReviewerAccountID: p.AccountID,
		ReviewNote:        reviewNote,
		Now:               clock.Now(h.Clock).UnixMilli(),
	})
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "subtitles.submission_not_found")
		return
	case errors.Is(err, api.ErrSubmissionNotPending):
		h.writeErr(w, r, http.StatusConflict, "subtitles.submission_not_pending")
		return
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}

	_ = audit.Emit(r.Context(), h.Audit, audit.Event{ // Best-effort audit emission after submission rejection.
		Action:  auditRejectSubmission,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("subtitle_submission", subm.SubmissionID),
		Outcome: audit.Succeeded,
	})

	h.Responder.OK(w, r, toSubmissionData(subm, "", ""))
}

func (h Handlers) triggerASR(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	videoUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	partID := strings.TrimSpace(r.PathValue("partId"))
	if !isValidPartID(partID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_part")
		return
	}
	info, ok := h.requireOwnerVideo(w, r, videoUUID, p)
	if !ok {
		return
	}

	var in TriggerASRRequest
	if r.ContentLength != 0 && r.Body != nil {
		if !h.Responder.Decode(w, r, &in) {
			return
		}
	}
	langHint := strings.TrimSpace(in.LanguageHint)
	if langHint != "" && !codec.ValidLanguage(langHint) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_input")
		return
	}
	label := strings.TrimSpace(in.Label)
	if utf8.RuneCountInString(label) > 64 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_input")
		return
	}
	sourceKey := strings.TrimSpace(in.SourceObjectKey)
	if sourceKey == "" && info.PartLinks != nil {
		candidate := strings.TrimSpace(info.PartLinks[partID])
		if objectstore.ValidObjectKey(candidate) {
			sourceKey = candidate
		}
	}
	if sourceKey != "" && !objectstore.ValidObjectKey(sourceKey) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "subtitles.invalid_input")
		return
	}

	if h.Enqueuer == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "subtitles.rate_limited", nil)
		return
	}
	defer release()

	payloadBytes, err := json.Marshal(worker.ASRPayload{
		VideoUUID:          info.VideoUUID,
		PartID:             partID,
		SourceObjectKey:    sourceKey,
		LanguageHint:       langHint,
		Label:              label,
		RequestedByAccount: p.AccountID,
		RequestedByUID:     p.UID,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}

	dedupeLang := langHint
	if dedupeLang == "" {
		dedupeLang = "auto"
	}
	jobID, err := h.Enqueuer.Enqueue(r.Context(), jobs.Request{
		Queue:       jobs.QueueMedia,
		Kind:        api.JobKindASR,
		DedupeKey:   "asr:" + info.VideoUUID + ":" + partID + ":" + dedupeLang,
		Payload:     payloadBytes,
		MaxAttempts: 3,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "subtitles.service_unavailable")
		return
	}

	_ = audit.Emit(r.Context(), h.Audit, audit.Event{ // Best-effort audit emission after ASR job is durably queued.
		Action:  auditTriggerASR,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("video", info.VideoUUID),
		Outcome: audit.Succeeded,
	})

	h.Responder.Created(w, r, TriggerASRData{
		JobID:        jobID,
		VideoUUID:    info.VideoUUID,
		PartID:       partID,
		LanguageHint: langHint,
		Status:       "queued",
	})
}
