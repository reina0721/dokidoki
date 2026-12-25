package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/internal/ladder"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/internal/worker"
)

const permAdminVideosModerate = "admin.videos.moderate"

var auditAdminTriggerTranscode = audit.Define("transcode.admin.trigger")

type adminTranscodeStore interface {
	ListAllJobs(ctx context.Context, status, videoUUID string, page, pageSize int) ([]api.TranscodeJob, int64, error)
}

type AdminPlaybackPreviewData struct {
	VideoUUID          string           `json:"videoUuid"`
	PartID             string           `json:"partId"`
	HasRenditions      bool             `json:"hasRenditions"`
	HLSMasterURL       string           `json:"hlsMasterUrl,omitempty"`
	DASHManifestURL    string           `json:"dashManifestUrl,omitempty"`
	AudioOnlyURL       string           `json:"audioOnlyUrl,omitempty"`
	FallbackPreviewURL string           `json:"fallbackPreviewUrl,omitempty"`
	SourceLink         string           `json:"sourceLink,omitempty"`
	DurationSeconds    float64          `json:"durationSeconds"`
	AudioTracks        []AudioTrackData `json:"audioTracks"`
	Renditions         []RenditionData  `json:"renditions"`
	ExpiresAt          string           `json:"expiresAt,omitempty"`
	UpdatedAt          string           `json:"updatedAt,omitempty"`
}

type AdminTriggerTranscodeRequest struct {
	SourceObjectKey   string   `json:"sourceObjectKey,omitempty"`
	Codecs            []string `json:"codecs,omitempty"`
	MaxHeight         int      `json:"maxHeight,omitempty"`
	PreserveHDR       *bool    `json:"preserveHdr,omitempty"`
	NormalizeLoudness *bool    `json:"normalizeLoudness,omitempty"`
	EmitAudioOnly     *bool    `json:"emitAudioOnly,omitempty"`
}

func resolveAdminFallbackPreviewURL(raw string) string {
	link := strings.TrimSpace(raw)
	if link == "" {
		return ""
	}
	lower := strings.ToLower(link)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(link, "/") {
		return link
	}
	return "/api/v1/admin/media/preview?assetKey=" + url.QueryEscape(link)
}

func (h Handlers) adminGetPlayback(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	ref := strings.TrimSpace(r.PathValue("videoRef"))
	if ref == "" || utf8.RuneCountInString(ref) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "transcode.invalid_ref")
		return
	}
	if h.Videos == nil || h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}
	info, found, err := h.Videos.ResolveAccess(r.Context(), ref)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "transcode.video_not_found")
		return
	}

	partID := strings.TrimSpace(r.URL.Query().Get("partId"))
	if partID != "" && !isValidPartID(partID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "transcode.invalid_part")
		return
	}
	targetPart := partID
	if targetPart == "" {
		if len(info.PartIDs) > 0 && info.PartIDs[0] != "" {
			targetPart = info.PartIDs[0]
		} else {
			targetPart = "1"
		}
	}

	var (
		rend      api.VideoRenditions
		rendFound bool
	)
	rend, rendFound, err = h.Store.GetRenditions(r.Context(), info.VideoUUID, targetPart)
	if err == nil && !rendFound && partID == "" {
		all, listErr := h.Store.ListRenditionsByVideo(r.Context(), info.VideoUUID)
		if listErr != nil {
			err = listErr
		} else if len(all) > 0 {
			rend, rendFound = all[0], true
			targetPart = rend.PartID
		}
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}

	sourceLink := ""
	if info.PartLinks != nil {
		sourceLink = strings.TrimSpace(info.PartLinks[targetPart])
	}
	fallbackURL := resolveAdminFallbackPreviewURL(sourceLink)

	if !rendFound {
		h.Responder.OK(w, r, AdminPlaybackPreviewData{
			VideoUUID:          info.VideoUUID,
			PartID:             targetPart,
			HasRenditions:      false,
			FallbackPreviewURL: fallbackURL,
			SourceLink:         sourceLink,
			DurationSeconds:    info.DurationSeconds,
			AudioTracks:        []AudioTrackData{},
			Renditions:         []RenditionData{},
		})
		return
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
	for _, item := range rend.Renditions {
		renditions = append(renditions, RenditionData{
			Name:      item.Name,
			Codec:     item.Codec,
			Width:     item.Width,
			Height:    item.Height,
			MaxFPS:    item.MaxFPS,
			VideoKbps: item.VideoKbps,
			AudioKbps: item.AudioKbps,
			HDR:       item.HDR,
		})
	}

	var hlsURL, dashURL, audioOnlyURL string
	var expiresAt time.Time
	grantExp := time.Unix(clock.Now(h.Clock).UTC().Add(manifestPresignTTL).Unix(), 0).UTC()
	tokenCache := make(map[string]string, 2)
	if rend.HLSMasterKey != "" {
		if signedURL, signErr := h.buildSignedStreamURL(rend.HLSMasterKey, true, nil, grantExp, tokenCache); signErr == nil {
			hlsURL = signedURL
			expiresAt = grantExp
		}
	}
	if rend.DASHManifestKey != "" {
		if signedURL, signErr := h.buildSignedStreamURL(rend.DASHManifestKey, true, nil, grantExp, tokenCache); signErr == nil {
			dashURL = signedURL
			if expiresAt.IsZero() {
				expiresAt = grantExp
			}
		}
	}
	if rend.AudioOnlyHLSKey != "" {
		if signedURL, signErr := h.buildSignedStreamURL(rend.AudioOnlyHLSKey, true, nil, grantExp, tokenCache); signErr == nil {
			audioOnlyURL = signedURL
			if expiresAt.IsZero() {
				expiresAt = grantExp
			}
		}
	}
	var expStr string
	if !expiresAt.IsZero() {
		expStr = expiresAt.UTC().Format(time.RFC3339)
	}
	dur := rend.DurationSeconds
	if dur <= 0 {
		dur = info.DurationSeconds
	}
	h.Responder.OK(w, r, AdminPlaybackPreviewData{
		VideoUUID:          rend.VideoUUID,
		PartID:             rend.PartID,
		HasRenditions:      true,
		HLSMasterURL:       hlsURL,
		DASHManifestURL:    dashURL,
		AudioOnlyURL:       audioOnlyURL,
		FallbackPreviewURL: fallbackURL,
		SourceLink:         sourceLink,
		DurationSeconds:    dur,
		AudioTracks:        audioTracks,
		Renditions:         renditions,
		ExpiresAt:          expStr,
		UpdatedAt:          formatMillis(rend.UpdatedAt),
	})
}

func (h Handlers) adminListJobs(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	as, ok := h.Store.(adminTranscodeStore)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "transcode.invalid_pagination", errs...)
		return
	}
	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	switch status {
	case "", "all", api.StatusQueued, api.StatusProcessing, api.StatusReady, api.StatusFailed:
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "transcode.invalid_input")
		return
	}
	videoUUID := strings.TrimSpace(r.URL.Query().Get("videoUuid"))
	if utf8.RuneCountInString(videoUUID) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "transcode.invalid_ref")
		return
	}

	rows, total, err := as.ListAllJobs(r.Context(), status, videoUUID, pg.Page, pg.PageSize)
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

func (h Handlers) adminTriggerTranscode(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	videoUUID := strings.TrimSpace(r.PathValue("videoUuid"))
	partID := strings.TrimSpace(r.PathValue("partId"))
	if videoUUID == "" || utf8.RuneCountInString(videoUUID) > 128 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "transcode.invalid_ref")
		return
	}
	if !isValidPartID(partID) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "transcode.invalid_part")
		return
	}
	if h.Videos == nil || h.Store == nil || h.Enqueuer == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}
	info, found, err := h.Videos.ResolveAccess(r.Context(), videoUUID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}
	if !found {
		h.writeErr(w, r, http.StatusNotFound, "transcode.video_not_found")
		return
	}

	var in AdminTriggerTranscodeRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !h.Responder.Decode(w, r, &in) {
			return
		}
	} else if r.Body != nil {
		_, _ = io.Copy(io.Discard, r.Body)
	}

	sourceKey := strings.TrimSpace(in.SourceObjectKey)
	if sourceKey == "" && info.PartLinks != nil {
		sourceKey = strings.TrimSpace(info.PartLinks[partID])
	}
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
		_ = h.Store.MarkFailed(r.Context(), jobID, "marshal_failed", nowMillis)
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
		_ = h.Store.MarkFailed(r.Context(), jobID, "enqueue_failed", nowMillis)
		h.writeErr(w, r, http.StatusServiceUnavailable, "transcode.service_unavailable")
		return
	}
	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  auditAdminTriggerTranscode,
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("video", info.VideoUUID),
		Outcome: audit.Succeeded,
	})
	h.Responder.Created(w, r, toJobData(jobDoc))
}
