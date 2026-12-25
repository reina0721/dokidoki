package httpapi

import (
	"context"
	"encoding/json"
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
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/internal/ladder"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/internal/worker"
)

const (
	manifestPresignTTL = 2 * time.Hour
	coverPresignTTL    = 1 * time.Hour
	spritePresignTTL   = 2 * time.Hour
)

var auditTriggerTranscode = audit.Define("transcode.job.trigger")

type Guard interface {
	Optional(func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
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

type Following interface {
	IsFollowing(context.Context, string, string) (bool, error)
}

type Handlers struct {
	Store        api.Store
	Videos       VideoAccessReader
	Enqueuer     jobs.Enqueuer
	Objects      objectstore.Store
	Guard        Guard
	Responder    transport.Responder
	Following    Following
	Entitlements entitlement.Evaluator
	Clock        clock.Source
	Random       io.Reader
	Admission    admission.Policy
	Audit        audit.Recorder
	StreamSecret []byte

	signer *streamSigner
}

func (h Handlers) Register(routes transport.Routes) error {
	h.signer = newStreamSigner(h.StreamSecret, h.Random)
	for _, rt := range []transport.Route{
		{Method: http.MethodPost, Path: "/api/v1/videos/{videoUuid}/parts/{partId}/transcode", Handle: h.Guard.RequireActiveSession(h.triggerTranscode)},
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoUuid}/transcode-jobs", Handle: h.Guard.RequireSession(h.listJobs)},
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoRef}/playback-manifest", Handle: h.Guard.Optional(h.getPlaybackManifest)},
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoUuid}/candidate-covers", Handle: h.Guard.RequireSession(h.listCandidateCovers)},
		{Method: http.MethodGet, Path: "/api/v1/videos/{videoRef}/parts/{partId}/sprites", Handle: h.Guard.Optional(h.getSprites)},
		{Method: http.MethodGet, Path: "/api/v1/videos/stream/{token}/{subpath...}", Streaming: true, Handle: http.HandlerFunc(h.streamMedia)},
		{Method: http.MethodGet, Path: "/api/v1/admin/videos/{videoRef}/playback", Permission: permAdminVideosModerate, Handle: h.Guard.RequirePermission(permAdminVideosModerate, h.adminGetPlayback)},
		{Method: http.MethodGet, Path: "/api/v1/admin/transcode/jobs", Permission: permAdminVideosModerate, Handle: h.Guard.RequirePermission(permAdminVideosModerate, h.adminListJobs)},
		{Method: http.MethodPost, Path: "/api/v1/admin/videos/{videoUuid}/parts/{partId}/transcode", Permission: permAdminVideosModerate, Handle: h.Guard.RequirePermission(permAdminVideosModerate, h.adminTriggerTranscode)},
	} {
		rt.ID = rt.Method + " " + rt.Path
		rt.OperationOwner = "transcode"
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

func (h Handlers) requireOwnerVideo(w http.ResponseWriter, r *http.Request, videoUUID string, p access.Principal) (VideoAccessInfo, bool) {
	if videoUUID == "" || utf8.RuneCountInString(videoUUID) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "transcode.invalid_ref")
		return VideoAccessInfo{}, false
	}
	if h.Videos == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return VideoAccessInfo{}, false
	}
	info, found, err := h.Videos.ResolveAccess(r.Context(), videoUUID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return VideoAccessInfo{}, false
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "transcode.video_not_found")
		return VideoAccessInfo{}, false
	}
	if !isOwnerOrCoCreator(info, p.AccountID) {
		h.writeErr(w, r, http.StatusForbidden, "transcode.forbidden")
		return VideoAccessInfo{}, false
	}
	return info, true
}

func (h Handlers) requireViewerVideo(w http.ResponseWriter, r *http.Request, ref string, viewer *access.Principal) (VideoAccessInfo, bool) {
	if ref == "" || utf8.RuneCountInString(ref) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "transcode.invalid_ref")
		return VideoAccessInfo{}, false
	}
	if h.Videos == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return VideoAccessInfo{}, false
	}
	info, found, err := h.Videos.ResolveAccess(r.Context(), ref)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return VideoAccessInfo{}, false
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "transcode.video_not_found")
		return VideoAccessInfo{}, false
	}

	isOwner := viewer != nil && isOwnerOrCoCreator(info, viewer.AccountID)
	if !isOwner {
		if info.Status != "published" {
			h.writeErr(w, r, http.StatusNotFound, "transcode.video_not_found")
			return VideoAccessInfo{}, false
		}
		switch info.Visibility {
		case "", "public", "unlisted":
		case "private":
			h.writeErr(w, r, http.StatusForbidden, "transcode.video_access_denied")
			return VideoAccessInfo{}, false
		case "followers_only":
			if viewer == nil || h.Following == nil {
				h.writeErr(w, r, http.StatusForbidden, "transcode.video_access_denied")
				return VideoAccessInfo{}, false
			}
			ok, followErr := h.Following.IsFollowing(r.Context(), viewer.AccountID, info.AuthorAccountID)
			if followErr != nil {
				h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
				return VideoAccessInfo{}, false
			}
			if !ok {
				h.writeErr(w, r, http.StatusForbidden, "transcode.video_access_denied")
				return VideoAccessInfo{}, false
			}
		case "password":
			token := strings.TrimSpace(r.Header.Get("X-Video-Access-Token"))
			if token == "" {
				h.writeErr(w, r, http.StatusForbidden, "transcode.video_access_denied")
				return VideoAccessInfo{}, false
			}
			ok, unlockErr := h.Videos.VerifyUnlockToken(r.Context(), info.VideoUUID, token)
			if unlockErr != nil {
				h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
				return VideoAccessInfo{}, false
			}
			if !ok {
				h.writeErr(w, r, http.StatusForbidden, "transcode.video_access_denied")
				return VideoAccessInfo{}, false
			}
		case entitlement.GateSponsorsOnly, entitlement.GateVIPOnly, entitlement.GatePaid:
			if h.Entitlements == nil {
				h.writeErr(w, r, http.StatusForbidden, "transcode.entitlement_required")
				return VideoAccessInfo{}, false
			}
			var viewerID string
			if viewer != nil {
				viewerID = viewer.AccountID
			}
			decision, entErr := h.Entitlements.CheckWorkAccess(r.Context(), entitlement.WorkAccessRequest{
				ViewerAccountID:  viewerID,
				CreatorAccountID: info.AuthorAccountID,
				WorkKind:         "video",
				WorkID:           info.VideoUUID,
				RequiredGate:     info.Visibility,
			})
			if entErr != nil {
				h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
				return VideoAccessInfo{}, false
			}
			if !decision.Allowed {
				h.writeErr(w, r, http.StatusForbidden, "transcode.entitlement_required")
				return VideoAccessInfo{}, false
			}
		default:
			h.writeErr(w, r, http.StatusForbidden, "transcode.video_access_denied")
			return VideoAccessInfo{}, false
		}

		if _, ok := h.Guard.CheckCompliance(w, r, viewer, info.AgeRating, info.YouthPoolApproved); !ok {
			return VideoAccessInfo{}, false
		}
	}
	return info, true
}

func (h Handlers) triggerTranscode(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	videoUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	partID := strings.TrimSpace(r.PathValue("partId"))
	if !isValidPartID(partID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "transcode.invalid_part")
		return
	}
	info, ok := h.requireOwnerVideo(w, r, videoUUID, p)
	if !ok {
		return
	}

	var in TriggerTranscodeRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	sourceKey := strings.TrimSpace(in.SourceObjectKey)
	if !objectstore.ValidObjectKey(sourceKey) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "transcode.invalid_input")
		return
	}
	codecs, ok := ladder.NormalizeCodecs(in.Codecs)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "transcode.invalid_input")
		return
	}
	maxHeight, ok := ladder.NormalizeMaxHeight(in.MaxHeight)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "transcode.invalid_input")
		return
	}
	preserveHDR := true
	if in.PreserveHDR != nil {
		preserveHDR = *in.PreserveHDR
	}
	normalizeLoudness := true
	if in.NormalizeLoudness != nil {
		normalizeLoudness = *in.NormalizeLoudness
	}
	emitAudioOnly := true
	if in.EmitAudioOnly != nil {
		emitAudioOnly = *in.EmitAudioOnly
	}

	if h.Store == nil || h.Enqueuer == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}

	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteRetryAfterError(h.Responder, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "transcode.rate_limited", nil)
		return
	}
	defer release()

	now := clock.Now(h.Clock).UTC()
	nowMillis := now.UnixMilli()
	jobID, err := entropy.UUIDv7At(entropy.Reader(h.Random), now)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}

	jobDoc := api.TranscodeJob{
		JobID:             jobID,
		VideoUUID:         info.VideoUUID,
		PartID:            partID,
		SourceObjectKey:   sourceKey,
		RequestedBy:       p.AccountID,
		Codecs:            codecs,
		MaxHeight:         maxHeight,
		PreserveHDR:       preserveHDR,
		NormalizeLoudness: normalizeLoudness,
		EmitAudioOnly:     emitAudioOnly,
		Status:            api.StatusQueued,
		ProgressPct:       0,
		Stage:             "queued",
		CreatedAt:         nowMillis,
		UpdatedAt:         nowMillis,
	}
	if err := h.Store.CreateJob(r.Context(), jobDoc); err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}

	payloadBytes, err := json.Marshal(worker.TranscodePayload{
		JobID:             jobID,
		VideoUUID:         info.VideoUUID,
		PartID:            partID,
		SourceObjectKey:   sourceKey,
		Codecs:            codecs,
		MaxHeight:         maxHeight,
		PreserveHDR:       preserveHDR,
		NormalizeLoudness: normalizeLoudness,
		EmitAudioOnly:     emitAudioOnly,
	})
	if err != nil {
		_ = h.Store.MarkFailed(r.Context(), jobID, "marshal_failed", nowMillis) // Mark orphaned job doc failed after marshal error.
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}

	if _, err := h.Enqueuer.Enqueue(r.Context(), jobs.Request{
		Queue:       jobs.QueueMedia,
		Kind:        api.JobKindTranscode,
		DedupeKey:   "transcode:" + info.VideoUUID + ":" + partID + ":" + jobID,
		Payload:     payloadBytes,
		MaxAttempts: 3,
	}); err != nil {
		_ = h.Store.MarkFailed(r.Context(), jobID, "enqueue_failed", nowMillis) // Mark orphaned job doc failed when queue rejects enqueue.
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}

	// Best-effort audit emission after job is durably persisted and enqueued.
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditTriggerTranscode,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("video", info.VideoUUID),
		Outcome: audit.Succeeded,
	})

	h.Responder.Created(w, r, toJobData(jobDoc))
}

func (h Handlers) listJobs(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	videoUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	info, ok := h.requireOwnerVideo(w, r, videoUUID, p)
	if !ok {
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "transcode.invalid_pagination", errs...)
		return
	}
	partID := strings.TrimSpace(r.URL.Query().Get("partId"))
	if partID != "" && !isValidPartID(partID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "transcode.invalid_part")
		return
	}
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}
	rows, total, err := h.Store.ListJobsByVideo(r.Context(), info.VideoUUID, partID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}
	out := make([]TranscodeJobData, 0, len(rows))
	for _, row := range rows {
		out = append(out, toJobData(row))
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) getPlaybackManifest(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	info, ok := h.requireViewerVideo(w, r, ref, viewer)
	if !ok {
		return
	}
	partID := strings.TrimSpace(r.URL.Query().Get("partId"))
	if partID != "" && !isValidPartID(partID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "transcode.invalid_part")
		return
	}
	if h.Store == nil || h.Objects == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}

	var (
		rend  api.VideoRenditions
		found bool
		err   error
	)
	if partID != "" {
		rend, found, err = h.Store.GetRenditions(r.Context(), info.VideoUUID, partID)
	} else {
		defaultPart := "1"
		if len(info.PartIDs) > 0 && info.PartIDs[0] != "" {
			defaultPart = info.PartIDs[0]
		}
		rend, found, err = h.Store.GetRenditions(r.Context(), info.VideoUUID, defaultPart)
		if err == nil && !found {
			all, listErr := h.Store.ListRenditionsByVideo(r.Context(), info.VideoUUID)
			if listErr != nil {
				err = listErr
			} else if len(all) > 0 {
				rend, found = all[0], true
			}
		}
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "transcode.renditions_not_found")
		return
	}

	var (
		hasPolicy        bool
		policy           entitlement.PlaybackPolicy
		viewerIsVIP      bool
		maxAllowedHeight int
		maxAllowedFPS    int
		allowHDR         = true
	)
	if h.Entitlements != nil {
		var viewerAccountID string
		if viewer != nil {
			viewerAccountID = viewer.AccountID
		}
		p, policyErr := h.Entitlements.GetPlaybackPolicy(r.Context(), viewerAccountID, info.AuthorAccountID, info.VideoUUID)
		if policyErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
			return
		}
		hasPolicy = true
		policy = p
		viewerIsVIP = policy.IsVIP
		maxAllowedHeight = policy.MaxHeight
		maxAllowedFPS = policy.MaxFPS
		allowHDR = policy.IsVIP || policy.AllowHDR
	}

	audioTracks := make([]AudioTrackData, 0, len(rend.AudioTracks))
	for _, a := range rend.AudioTracks {
		audioTracks = append(audioTracks, AudioTrackData{
			Index:    a.Index,
			Language: a.Language,
			Title:    a.Title,
			Codec:    a.Codec,
			Channels: a.Channels,
		})
	}
	renditions := make([]RenditionData, 0, len(rend.Renditions))
	var lockedTiers []string
	var unlockedMaxHeight, unlockedMaxFPS int
	for _, item := range rend.Renditions {
		rd := RenditionData{
			Name:      item.Name,
			Codec:     item.Codec,
			Width:     item.Width,
			Height:    item.Height,
			MaxFPS:    item.MaxFPS,
			VideoKbps: item.VideoKbps,
			AudioKbps: item.AudioKbps,
			HDR:       item.HDR,
		}
		if hasPolicy && !policy.IsVIP {
			if (policy.VIPMinHeight > 0 && item.Height >= policy.VIPMinHeight && (policy.VIPMinFPS <= 0 || item.MaxFPS >= policy.VIPMinFPS)) ||
				(policy.VIPMinHeight > 0 && item.Height > policy.VIPMinHeight) ||
				(policy.VIPRequiresHDR && item.HDR) {
				rd.Locked = true
				rd.RequiredEntitlement = "vip"
				lockedTiers = append(lockedTiers, item.Name)
			}
		}
		if !rd.Locked {
			if item.Height > unlockedMaxHeight {
				unlockedMaxHeight = item.Height
			}
			if item.MaxFPS > unlockedMaxFPS {
				unlockedMaxFPS = item.MaxFPS
			}
		}
		renditions = append(renditions, rd)
	}
	if hasPolicy {
		if maxAllowedHeight == 0 {
			maxAllowedHeight = unlockedMaxHeight
			if maxAllowedHeight == 0 && !policy.IsVIP && policy.VIPMinHeight > 0 && policy.VIPMinFPS > 0 {
				maxAllowedHeight = policy.VIPMinHeight
			}
		}
		if maxAllowedFPS == 0 {
			maxAllowedFPS = unlockedMaxFPS
		}
	}

	allowHQ := !hasPolicy || (policy.IsVIP && allowHDR && len(lockedTiers) == 0)
	if hasPolicy && !policy.IsVIP && !policy.VIPRequiresHDR && policy.VIPMinHeight <= 0 && allowHDR && len(lockedTiers) == 0 {
		allowHQ = true
	}

	var hlsURL, dashURL, audioOnlyURL string
	var expiresAt time.Time
	grantExp := time.Unix(clock.Now(h.Clock).UTC().Add(manifestPresignTTL).Unix(), 0).UTC()
	tokenCache := make(map[string]string, 2)
	if rend.HLSMasterKey != "" {
		signedURL, signErr := h.buildSignedStreamURL(rend.HLSMasterKey, allowHQ, lockedTiers, grantExp, tokenCache)
		if signErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
			return
		}
		hlsURL = signedURL
		expiresAt = grantExp
	}
	if rend.DASHManifestKey != "" {
		signedURL, signErr := h.buildSignedStreamURL(rend.DASHManifestKey, allowHQ, lockedTiers, grantExp, tokenCache)
		if signErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
			return
		}
		dashURL = signedURL
		if expiresAt.IsZero() {
			expiresAt = grantExp
		}
	}
	if rend.AudioOnlyHLSKey != "" {
		signedURL, signErr := h.buildSignedStreamURL(rend.AudioOnlyHLSKey, allowHQ, lockedTiers, grantExp, tokenCache)
		if signErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
			return
		}
		audioOnlyURL = signedURL
		if expiresAt.IsZero() {
			expiresAt = grantExp
		}
	}

	var expStr string
	if !expiresAt.IsZero() {
		expStr = expiresAt.UTC().Format(time.RFC3339)
	}
	h.Responder.OK(w, r, PlaybackManifestData{
		VideoUUID:          rend.VideoUUID,
		PartID:             rend.PartID,
		HLSMasterURL:       hlsURL,
		DASHManifestURL:    dashURL,
		AudioOnlyURL:       audioOnlyURL,
		HDRPreserved:       rend.HDRPreserved,
		LoudnessNormalized: rend.LoudnessNormalized,
		DurationSeconds:    rend.DurationSeconds,
		AudioTracks:        audioTracks,
		Renditions:         renditions,
		ViewerIsVIP:        viewerIsVIP,
		MaxAllowedHeight:   maxAllowedHeight,
		MaxAllowedFPS:      maxAllowedFPS,
		AllowHDR:           allowHDR,
		ExpiresAt:          expStr,
		UpdatedAt:          formatMillis(rend.UpdatedAt),
	})
}

func (h Handlers) listCandidateCovers(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	videoUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	info, ok := h.requireOwnerVideo(w, r, videoUUID, p)
	if !ok {
		return
	}
	partID := strings.TrimSpace(r.URL.Query().Get("partId"))
	if partID != "" && !isValidPartID(partID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "transcode.invalid_part")
		return
	}
	if h.Store == nil || h.Objects == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}

	var rendList []api.VideoRenditions
	if partID != "" {
		rend, found, err := h.Store.GetRenditions(r.Context(), info.VideoUUID, partID)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
			return
		}
		if found {
			rendList = []api.VideoRenditions{rend}
		}
	} else {
		var err error
		rendList, err = h.Store.ListRenditionsByVideo(r.Context(), info.VideoUUID)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
			return
		}
	}

	out := make([]CandidateCoverData, 0)
	for _, rend := range rendList {
		for _, c := range rend.CandidateCovers {
			grant, signErr := h.Objects.PresignGet(r.Context(), objectstore.PresignInput{
				Key:     c.AssetKey,
				Expires: coverPresignTTL,
			})
			if signErr != nil {
				h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
				return
			}
			var expStr string
			if !grant.ExpiresAt.IsZero() {
				expStr = grant.ExpiresAt.UTC().Format(time.RFC3339)
			}
			out = append(out, CandidateCoverData{
				Index:      c.Index,
				PartID:     rend.PartID,
				AssetKey:   c.AssetKey,
				PreviewURL: grant.URL,
				BlurHash:   c.BlurHash,
				Width:      c.Width,
				Height:     c.Height,
				ExpiresAt:  expStr,
			})
		}
	}
	h.Responder.OK(w, r, out)
}

func (h Handlers) getSprites(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	partID := strings.TrimSpace(r.PathValue("partId"))
	if !isValidPartID(partID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "transcode.invalid_part")
		return
	}
	info, ok := h.requireViewerVideo(w, r, ref, viewer)
	if !ok {
		return
	}
	if h.Store == nil || h.Objects == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}
	rend, found, err := h.Store.GetRenditions(r.Context(), info.VideoUUID, partID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}
	if !found || rend.Sprites.WebVTTKey == "" {
		h.writeErr(w, r, http.StatusNotFound, "transcode.sprites_not_found")
		return
	}

	grantExp := time.Unix(clock.Now(h.Clock).UTC().Add(spritePresignTTL).Unix(), 0).UTC()
	tokenCache := make(map[string]string, 1)
	vttURL, err := h.buildSignedStreamURL(rend.Sprites.WebVTTKey, true, nil, grantExp, tokenCache)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}
	spriteURLs := make([]string, 0, len(rend.Sprites.SpriteKeys))
	for _, sk := range rend.Sprites.SpriteKeys {
		spURL, signErr := h.buildSignedStreamURL(sk, true, nil, grantExp, tokenCache)
		if signErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
			return
		}
		spriteURLs = append(spriteURLs, spURL)
	}
	expStr := grantExp.UTC().Format(time.RFC3339)
	h.Responder.OK(w, r, SpritesData{
		VideoUUID:   rend.VideoUUID,
		PartID:      rend.PartID,
		WebVTTURL:   vttURL,
		SpriteURLs:  spriteURLs,
		ThumbWidth:  rend.Sprites.ThumbWidth,
		ThumbHeight: rend.Sprites.ThumbHeight,
		IntervalSec: rend.Sprites.IntervalSec,
		CueCount:    rend.Sprites.CueCount,
		ExpiresAt:   expStr,
	})
}
