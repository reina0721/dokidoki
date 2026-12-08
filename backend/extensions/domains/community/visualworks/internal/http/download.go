package httpapi

import (
	"fmt"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/api"
)

func safeDownloadFilename(workID string, pageOrder int, key string) string {
	ext := strings.ToLower(path.Ext(key))
	if ext == "" || len(ext) > 8 || strings.ContainsAny(ext, "\"\\/\r\n; ") {
		ext = ".jpg"
	}
	var b strings.Builder
	for _, r := range workID {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	base := b.String()
	if base == "" {
		base = "visual-work"
	}
	if pageOrder <= 0 {
		pageOrder = 1
	}
	return fmt.Sprintf("%s-p%d%s", base, pageOrder, ext)
}

func (h Handlers) presignOriginalDownload(w http.ResponseWriter, r *http.Request, principal *access.Principal) {
	cfg := h.loadConfig(r.Context())
	if !cfg.Enabled {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.feature_disabled")
		return
	}

	var subj admission.Subject
	viewerID := ""
	if principal != nil {
		viewerID = principal.AccountID
		subj = admission.VerifiedUUID(viewerID)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Signing, subj)
	defer release()
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}

	workID := strings.TrimSpace(r.PathValue("workId"))
	pageID := strings.TrimSpace(r.PathValue("pageId"))
	if workID == "" {
		h.writeErr(w, r, http.StatusNotFound, "visualworks.not_found")
		return
	}
	if pageID == "" {
		h.writeErr(w, r, http.StatusNotFound, "visualworks.page_not_found")
		return
	}

	work, err := h.Store.GetWork(r.Context(), workID)
	if err != nil {
		h.writeStoreErr(w, r, err)
		return
	}

	pageIdx := -1
	for i := range work.Pages {
		if work.Pages[i].PageID == pageID {
			pageIdx = i
			break
		}
	}
	if pageIdx < 0 {
		h.writeErr(w, r, http.StatusNotFound, "visualworks.page_not_found")
		return
	}

	isOwner := viewerID != "" && viewerID == work.AuthorAccountID
	youthOnly := false
	if !isOwner {
		comp, err := h.Guard.EvaluateCompliance(r.Context(), principal, access.RatingAll, true)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.service_unavailable")
			return
		}
		youthOnly = comp.YouthOnly
		if youthOnly && work.SensitivityRating == api.SensitivitySensitiveMask {
			h.writeErr(w, r, http.StatusForbidden, "visualworks.youth_mode_restricted")
			return
		}
		youthEligible := work.YouthPoolApproved || work.SensitivityRating == api.SensitivityAllAges
		if _, ok := h.Guard.CheckCompliance(w, r, principal, work.AgeRating, youthEligible); !ok {
			return
		}
	}

	dec, err := h.checker().CanDownloadOriginal(r.Context(), viewerID, work, youthOnly)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.service_unavailable")
		return
	}
	if !dec.Allowed {
		_ = audit.Emit(r.Context(), h.Audit, audit.Event{
			Action:  actionOriginalDownload,
			Actor:   audit.UUID(viewerID),
			Object:  audit.Ref("visual_work", work.WorkID),
			Outcome: audit.Denied,
		}) // Best-effort audit telemetry on denied original download.
		switch dec.Reason {
		case "auth_required":
			h.writeErr(w, r, http.StatusUnauthorized, "visualworks.auth_required")
		case "blocked":
			h.writeErr(w, r, http.StatusForbidden, "visualworks.blocked")
		case "youth_mode_restricted":
			h.writeErr(w, r, http.StatusForbidden, "visualworks.youth_mode_restricted")
		case "access_denied":
			h.writeErr(w, r, http.StatusForbidden, "visualworks.access_denied")
		case "followers_only":
			h.writeErr(w, r, http.StatusForbidden, "visualworks.download_followers_only")
		case "entitlement_required":
			h.writeErr(w, r, http.StatusForbidden, "visualworks.download_entitlement_required")
		default:
			h.writeErr(w, r, http.StatusForbidden, "visualworks.download_forbidden")
		}
		return
	}

	page := work.Pages[pageIdx]
	scrubbedKey := strings.TrimSpace(page.ScrubbedKey)
	exifScrubbed := page.EXIFScrubbed

	// Refresh extended metadata from assets.metadata@1 when scrubbed original is required and not yet cached.
	if work.ScrubOriginalExif && scrubbedKey == "" && h.AssetMeta != nil {
		if ext, found, mErr := h.AssetMeta.GetExtendedMetadata(r.Context(), page.AssetKey); mErr == nil && found {
			if strings.TrimSpace(ext.ScrubbedKey) != "" {
				scrubbedKey = strings.TrimSpace(ext.ScrubbedKey)
				exifScrubbed = true
				work.Pages[pageIdx].ScrubbedKey = scrubbedKey
				work.Pages[pageIdx].EXIFScrubbed = true
				_ = h.Store.SyncPagesMetadata(r.Context(), work.WorkID, work.Pages, work.DominantColors, work.PrimaryColorHex, h.nowMillis()) // Best-effort sync of newly ready scrubbedKey.
			}
		}
	}

	downloadKey := page.AssetKey
	if work.ScrubOriginalExif {
		// Fail closed: never leak raw un-scrubbed EXIF original while scrubbing is still pending.
		if scrubbedKey == "" {
			h.writeErr(w, r, http.StatusConflict, "visualworks.scrub_pending")
			return
		}
		downloadKey = scrubbedKey
		exifScrubbed = true
	}

	if h.Objects == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.storage_unavailable")
		return
	}

	filename := safeDownloadFilename(work.WorkID, page.PageOrder, downloadKey)
	ttl := time.Duration(cfg.DownloadURLTTLSeconds) * time.Second
	grant, err := h.Objects.PresignGet(r.Context(), objectstore.PresignInput{
		Key:                downloadKey,
		Expires:            ttl,
		ContentDisposition: fmt.Sprintf(`attachment; filename="%s"`, filename),
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "visualworks.storage_unavailable")
		return
	}

	method := grant.Method
	if method == "" {
		method = http.MethodGet
	}

	_ = audit.Emit(r.Context(), h.Audit, audit.Event{
		Action:  actionOriginalDownload,
		Actor:   audit.UUID(viewerID),
		Object:  audit.Ref("visual_work", work.WorkID),
		Outcome: audit.Succeeded,
	}) // Best-effort audit telemetry on granted original download.

	w.Header().Set("Cache-Control", "no-store")
	h.Responder.OK(w, r, OriginalDownloadDTO{
		DownloadURL:     grant.URL,
		Method:          method,
		Headers:         grant.Headers,
		ExpiresAt:       grant.ExpiresAt.UTC().Format(time.RFC3339),
		Filename:        filename,
		EXIFScrubbed:    exifScrubbed,
		EffectivePolicy: dec.EffectivePolicy,
	})
}
