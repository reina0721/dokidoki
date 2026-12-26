package issue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/naming"
	"golang.org/x/sync/errgroup"
)

const JobKindProcessImage = "assets.process_image"

func validPurpose(purpose string) bool {
	switch purpose {
	case "avatar", "profile-banner", "video-cover", "group-cover", "favorite-cover",
		"circle-icon", "circle-banner", "circle-image", "topic-cover", "banner-image", "watermark-image",
		"moment-image", "moment-live-video", "article-cover", "article-image", "article-attachment",
		"comment-image", "collection-cover", "subtitle-file", "video-stream",
		"data-export", "studio-report", "appeal-evidence", "copyright-evidence",
		"illustration-image", "manga-page", "photo-original", "qa-image", "wiki-image", "poll-image",
		"form-attachment", "form-export", "commerce-cover", "commerce-asset", "merch-image", "promo-creative":
		return true
	default:
		return false
	}
}

func isImagePurpose(purpose string) bool {
	switch purpose {
	case "avatar", "profile-banner", "video-cover", "group-cover", "favorite-cover",
		"circle-icon", "circle-banner", "circle-image", "topic-cover", "banner-image", "watermark-image",
		"moment-image", "article-cover", "article-image", "comment-image", "collection-cover",
		"illustration-image", "manga-page", "photo-original", "qa-image", "wiki-image", "poll-image",
		"commerce-cover", "merch-image", "promo-creative":
		return true
	default:
		return false
	}
}

func isRichImagePurpose(purpose string) bool {
	switch purpose {
	case "illustration-image", "manga-page", "photo-original":
		return true
	default:
		return false
	}
}

type PurposeUploads struct {
	Clock        clock.Source
	Random       io.Reader
	Objects      objectstore.Store
	ImageAdapter api.ImageAdapter
	Journal      api.Journal
	Enqueuer     jobs.Enqueuer
	UploadPolicy func() quota.UploadPolicy
	Tier         api.TierResolver
}

func (p PurposeUploads) policy() quota.UploadPolicy {
	if p.UploadPolicy != nil {
		return p.UploadPolicy()
	}
	return quota.DefaultUploadPolicy()
}

func (p PurposeUploads) SignDirectUpload(ctx context.Context, owner, purpose, contentType string, maxBytes int64) (api.DirectUploadGrant, error) {
	if owner == "" || !validPurpose(purpose) {
		return api.DirectUploadGrant{}, errors.New("invalid upload owner or purpose")
	}
	pol := p.policy()
	tier, owners := p.Tier.ResolveIdentity(ctx, owner)
	var dailyBytes int64
	if eff, ok := pol.ResolveForTier(purpose, tier); ok {
		if strings.TrimSpace(contentType) != "" && !eff.AllowsMIME(contentType) {
			return api.DirectUploadGrant{}, api.ErrUnsupportedMediaType
		}
		if maxBytes <= 0 {
			maxBytes = eff.MaxFileBytes
		} else if eff.MaxFileBytes > 0 && maxBytes > eff.MaxFileBytes {
			return api.DirectUploadGrant{}, api.NewFileQuotaError(ctx)
		}
		dailyBytes = eff.DailyQuotaBytes
	}
	now := clock.Now(p.Clock).UTC()
	ttlSec := pol.DirectSignTTLSeconds
	if ttlSec <= 0 {
		ttlSec = 660
	}
	ttl := time.Duration(ttlSec) * time.Second
	expiry := now.Add(ttl)
	safeOwner := strings.NewReplacer("/", "-", "\\", "-", "?", "-", "#", "-").Replace(owner)
	name, err := naming.Name(purpose+"-"+safeOwner, now, entropy.Reader(p.Random))
	if err != nil {
		return api.DirectUploadGrant{}, err
	}
	var declared *int64
	if maxBytes > 0 {
		declared = &maxBytes
	}
	r := api.Reservation{ID: name, Name: name, Owner: owner, Purpose: purpose, DeclaredBytes: declared, Created: now, Expires: expiry}
	if err := reserveWithDailyQuota(ctx, p.Journal, r, owners, dailyBytes); err != nil {
		return api.DirectUploadGrant{}, err
	}
	var grant api.DirectUploadGrant
	var signErr error
	if p.Objects != nil {
		pg, err := p.Objects.PresignPut(ctx, objectstore.PresignInput{
			Key:         name,
			Expires:     ttl,
			ContentType: contentType,
			MaxBytes:    maxBytes,
		})
		signErr = err
		if err == nil {
			uploadURL := pg.URL
			headers := pg.Headers
			method := pg.Method
			effectiveMode := strings.TrimSpace(pg.TransportMode)
			if effectiveMode == "" {
				effectiveMode = objectstore.NormalizeTransportMode(pol.UploadTransportMode)
			}
			if effectiveMode == objectstore.TransportProxy && pg.RelayURL != "" {
				uploadURL = pg.RelayURL
				headers = nil
				method = "PUT"
			}
			grant = api.DirectUploadGrant{
				AssetKey:  name,
				UploadURL: uploadURL,
				Method:    method,
				Headers:   headers,
				ExpiresAt: pg.ExpiresAt.UnixMilli(),
			}
			if grant.Method == "" {
				grant.Method = "PUT"
			}
		}
	} else if p.ImageAdapter != nil && isImagePurpose(purpose) {
		if err := p.ImageAdapter.CheckImage(ctx); err != nil {
			signErr = err
		} else {
			dest, err := p.ImageAdapter.SignImage(ctx, name, expiry)
			signErr = err
			if err == nil {
				grant = api.DirectUploadGrant{
					AssetKey:  name,
					UploadURL: dest,
					Method:    "POST",
					ExpiresAt: expiry.UnixMilli(),
				}
			}
		}
	} else {
		signErr = objectstore.ErrUnavailable
	}
	issued := signErr == nil && grant.UploadURL != ""
	if err := finish(ctx, p.Journal, r.ID, issued); err != nil {
		return api.DirectUploadGrant{}, err
	}
	if signErr != nil {
		return api.DirectUploadGrant{}, signErr
	}
	return grant, nil
}

// ConfirmDirectUpload stats a completed direct upload in object storage and verifies
// its actual stored byte size against both the reservation's declaredBytes and the
// caller's tier MaxFileBytes. Oversized objects are deleted immediately.
func (p PurposeUploads) ConfirmDirectUpload(ctx context.Context, owner, assetKey string) (objectstore.ObjectInfo, error) {
	if strings.TrimSpace(owner) == "" || strings.TrimSpace(assetKey) == "" {
		return objectstore.ObjectInfo{}, errors.New("owner and assetKey are required")
	}
	if p.Objects == nil {
		return objectstore.ObjectInfo{}, objectstore.ErrUnavailable
	}
	var declaredLimit int64
	var purpose string
	if qj, ok := p.Journal.(api.DailyQuotaJournal); ok {
		res, found, err := qj.LookupReservation(ctx, assetKey)
		if err != nil {
			return objectstore.ObjectInfo{}, err
		}
		if found {
			if res.Owner != "" && res.Owner != owner {
				return objectstore.ObjectInfo{}, api.ErrOwnershipMismatch
			}
			purpose = res.Purpose
			if res.DeclaredBytes != nil && *res.DeclaredBytes > 0 {
				declaredLimit = *res.DeclaredBytes
			}
		}
	}
	info, err := p.Objects.HeadObject(ctx, assetKey)
	if err != nil {
		return objectstore.ObjectInfo{}, err
	}
	var tierLimit int64
	var expectedCategory string
	var allowTIFF bool
	if isImagePurpose(purpose) {
		expectedCategory = "image"
		allowTIFF = isRichImagePurpose(purpose)
	} else if purpose == "video-stream" || purpose == "moment-live-video" {
		expectedCategory = "video"
	} else if purpose == "article-attachment" {
		expectedCategory = "attachment"
	}
	if purpose != "" {
		tier := p.Tier.ResolveOwnerTier(ctx, owner)
		if eff, ok := p.policy().ResolveForTier(purpose, tier); ok {
			if eff.MaxFileBytes > 0 {
				tierLimit = eff.MaxFileBytes
			}
			if expectedCategory == "" {
				expectedCategory = inferSingleMIMECategory(eff.AllowedMIMEs)
			}
		}
	}
	if cat := mimeCategory(info.ContentType); cat != "" && expectedCategory == "" {
		expectedCategory = cat
	}
	if (declaredLimit > 0 && info.Size > declaredLimit) || (tierLimit > 0 && info.Size > tierLimit) {
		purgeOversizedObject(ctx, p.Objects, assetKey)
		abortReservation(ctx, p.Journal, assetKey)
		return objectstore.ObjectInfo{}, api.NewFileQuotaError(ctx)
	}
	if expectedCategory != "" {
		header, hErr := readObjectMagicHeader(ctx, p.Objects, assetKey)
		if hErr != nil {
			return objectstore.ObjectInfo{}, hErr
		}
		if !matchesMagicBytesCategory(header, expectedCategory, info.ContentType, allowTIFF) {
			purgeOversizedObject(ctx, p.Objects, assetKey)
			abortReservation(ctx, p.Journal, assetKey)
			return objectstore.ObjectInfo{}, api.ErrUnsupportedMediaType
		}
	}
	return info, nil
}

// EnqueueImageProcess submits an explicit image-processing job for an uploaded image asset.
func (p PurposeUploads) EnqueueImageProcess(ctx context.Context, in api.ImageProcessEnqueueInput) (string, error) {
	if strings.TrimSpace(in.AssetKey) == "" {
		return "", errors.New("assetKey is required")
	}
	if strings.TrimSpace(in.Owner) == "" {
		return "", errors.New("owner is required")
	}
	if !isImagePurpose(in.Purpose) {
		return "", fmt.Errorf("purpose %q is not an image purpose", in.Purpose)
	}
	if p.Enqueuer == nil {
		return "", jobs.ErrUnavailable
	}
	if p.Objects != nil {
		if info, hErr := p.Objects.HeadObject(ctx, in.AssetKey); hErr == nil {
			var declaredLimit int64
			if qj, ok := p.Journal.(api.DailyQuotaJournal); ok {
				if res, found, lErr := qj.LookupReservation(ctx, in.AssetKey); lErr == nil && found {
					if res.Owner != "" && res.Owner != in.Owner {
						return "", api.ErrOwnershipMismatch
					}
					if res.DeclaredBytes != nil && *res.DeclaredBytes > 0 {
						declaredLimit = *res.DeclaredBytes
					}
				}
			}
			var tierLimit int64
			tier := p.Tier.ResolveOwnerTier(ctx, in.Owner)
			if eff, ok := p.policy().ResolveForTier(in.Purpose, tier); ok && eff.MaxFileBytes > 0 {
				tierLimit = eff.MaxFileBytes
			}
			if (declaredLimit > 0 && info.Size > declaredLimit) || (tierLimit > 0 && info.Size > tierLimit) {
				purgeOversizedObject(ctx, p.Objects, in.AssetKey)
				abortReservation(ctx, p.Journal, in.AssetKey)
				return "", api.NewFileQuotaError(ctx)
			}
		}
	}
	payload, err := json.Marshal(ImageProcessPayload{
		AssetKey:          in.AssetKey,
		Owner:             in.Owner,
		Purpose:           in.Purpose,
		ExtractEXIF:       in.ExtractEXIF,
		StripGPS:          in.StripGPS,
		ExtractPalette:    in.ExtractPalette,
		PaletteMaxColors:  in.PaletteMaxColors,
		ScrubOriginalEXIF: in.ScrubOriginalEXIF,
		WatermarkEnabled:  in.WatermarkEnabled,
		WatermarkText:     in.WatermarkText,
		WatermarkOpacity:  in.WatermarkOpacity,
	})
	if err != nil {
		return "", fmt.Errorf("encode image process payload: %w", err)
	}
	return p.Enqueuer.Enqueue(ctx, jobs.Request{
		Queue:     jobs.QueueMedia,
		Kind:      JobKindProcessImage,
		DedupeKey: "imgproc:" + in.AssetKey,
		Payload:   payload,
	})
}

type MultipartService struct {
	Clock        clock.Source
	Random       io.Reader
	Store        api.MultipartStore
	Objects      objectstore.Store
	Enqueuer     jobs.Enqueuer
	UploadPolicy func() quota.UploadPolicy
	Tier         api.TierResolver
}

func (m MultipartService) policy() quota.UploadPolicy {
	if m.UploadPolicy != nil {
		return m.UploadPolicy()
	}
	return quota.DefaultUploadPolicy()
}

func (m MultipartService) InitMultipart(ctx context.Context, owner, purpose, contentType string, declaredBytes int64) (api.MultipartSession, error) {
	if owner == "" || !validPurpose(purpose) {
		return api.MultipartSession{}, errors.New("invalid multipart upload owner or purpose")
	}
	if declaredBytes <= 0 {
		return api.MultipartSession{}, api.ErrInvalidByteCount
	}
	if m.Objects == nil {
		return api.MultipartSession{}, objectstore.ErrUnavailable
	}
	pol := m.policy()
	tier, owners := m.Tier.ResolveIdentity(ctx, owner)
	var dailyBytes int64
	if eff, ok := pol.ResolveForTier(purpose, tier); ok {
		if strings.TrimSpace(contentType) != "" && !eff.AllowsMIME(contentType) {
			return api.MultipartSession{}, api.ErrUnsupportedMediaType
		}
		if eff.MaxFileBytes > 0 && declaredBytes > eff.MaxFileBytes {
			return api.MultipartSession{}, api.NewFileQuotaError(ctx)
		}
		dailyBytes = eff.DailyQuotaBytes
	}
	now := clock.Now(m.Clock).UTC()
	sessHours := pol.MultipartSessionHours
	if sessHours <= 0 {
		sessHours = 6
	}
	expiry := now.Add(time.Duration(sessHours) * time.Hour)
	safeOwner := strings.NewReplacer("/", "-", "\\", "-", "?", "-", "#", "-").Replace(owner)
	key, err := naming.Name(purpose+"-"+safeOwner, now, entropy.Reader(m.Random))
	if err != nil {
		return api.MultipartSession{}, err
	}
	uploadID, err := entropy.UUIDv7At(entropy.Reader(m.Random), now)
	if err != nil {
		return api.MultipartSession{}, err
	}
	r := api.Reservation{ID: key, Name: key, Owner: owner, Purpose: purpose, DeclaredBytes: &declaredBytes, Created: now, Expires: expiry}
	if err := reserveWithDailyQuota(ctx, m.Store, r, owners, dailyBytes); err != nil {
		return api.MultipartSession{}, err
	}
	initRes, initErr := m.Objects.InitMultipart(ctx, key, contentType)
	if err := finish(ctx, m.Store, r.ID, initErr == nil && initRes.UploadID != ""); err != nil {
		return api.MultipartSession{}, err
	}
	if initErr != nil {
		return api.MultipartSession{}, initErr
	}
	if err := m.Store.CreateMultipartSession(ctx, api.MultipartSessionRecord{
		UploadID:         uploadID,
		ProviderUploadID: initRes.UploadID,
		ObjectKey:        key,
		Owner:            owner,
		Purpose:          purpose,
		ContentType:      contentType,
		DeclaredBytes:    declaredBytes,
		Status:           "open",
		CreatedAt:        now,
		ExpiresAt:        expiry,
	}); err != nil {
		return api.MultipartSession{}, err
	}
	return api.MultipartSession{
		UploadID:  uploadID,
		AssetKey:  key,
		Purpose:   purpose,
		ExpiresAt: expiry.UnixMilli(),
	}, nil
}

func (m MultipartService) partTTL() time.Duration {
	mins := m.policy().PartSignTTLMinutes
	if mins <= 0 {
		mins = 30
	}
	return time.Duration(mins) * time.Minute
}

func (m MultipartService) GetMultipartStatus(ctx context.Context, owner, uploadID string) (api.MultipartUploadStatus, error) {
	if m.Objects == nil {
		return api.MultipartUploadStatus{}, objectstore.ErrUnavailable
	}
	sess, found, err := m.Store.FindMultipartSession(ctx, uploadID)
	if err != nil {
		return api.MultipartUploadStatus{}, err
	}
	if !found || sess.Status != "open" {
		return api.MultipartUploadStatus{}, objectstore.ErrNotFound
	}
	if sess.Owner != owner {
		return api.MultipartUploadStatus{}, objectstore.ErrOwnershipMismatch
	}
	now := clock.Now(m.Clock).UTC()
	if !sess.ExpiresAt.IsZero() && !now.Before(sess.ExpiresAt) {
		return api.MultipartUploadStatus{}, objectstore.ErrNotFound
	}
	parts := []api.UploadedPartInfo{}
	if lister, ok := m.Objects.(objectstore.MultipartPartLister); ok {
		listed, err := lister.ListMultipartParts(ctx, sess.ObjectKey, sess.ProviderUploadID)
		if err != nil {
			if errors.Is(err, objectstore.ErrNotFound) {
				return api.MultipartUploadStatus{}, objectstore.ErrNotFound
			}
			return api.MultipartUploadStatus{}, err
		}
		parts = make([]api.UploadedPartInfo, 0, len(listed))
		for _, item := range listed {
			parts = append(parts, api.UploadedPartInfo{
				PartNumber: item.PartNumber,
				ETag:       item.ETag,
				Size:       item.Size,
			})
		}
		slices.SortFunc(parts, func(a, b api.UploadedPartInfo) int {
			if a.PartNumber < b.PartNumber {
				return -1
			}
			if a.PartNumber > b.PartNumber {
				return 1
			}
			return 0
		})
	}
	return api.MultipartUploadStatus{
		UploadID:      sess.UploadID,
		AssetKey:      sess.ObjectKey,
		Purpose:       sess.Purpose,
		ContentType:   sess.ContentType,
		DeclaredBytes: sess.DeclaredBytes,
		Status:        sess.Status,
		Parts:         parts,
		ExpiresAt:     sess.ExpiresAt.UnixMilli(),
	}, nil
}

func (m MultipartService) PresignPart(ctx context.Context, owner, uploadID string, partNumber int32) (api.PartGrant, error) {
	if partNumber < 1 || partNumber > 10000 {
		return api.PartGrant{}, errors.New("partNumber must be between 1 and 10000")
	}
	if m.Objects == nil {
		return api.PartGrant{}, objectstore.ErrUnavailable
	}
	sess, found, err := m.Store.FindMultipartSession(ctx, uploadID)
	if err != nil {
		return api.PartGrant{}, err
	}
	if !found || sess.Status != "open" {
		return api.PartGrant{}, objectstore.ErrNotFound
	}
	if sess.Owner != owner {
		return api.PartGrant{}, objectstore.ErrOwnershipMismatch
	}
	grant, err := m.Objects.PresignUploadPart(ctx, sess.ObjectKey, sess.ProviderUploadID, partNumber, m.partTTL())
	if err != nil {
		return api.PartGrant{}, err
	}
	method := grant.Method
	if method == "" {
		method = "PUT"
	}
	return api.PartGrant{
		PartNumber:    partNumber,
		UploadURL:     grant.URL,
		RelayURL:      grant.RelayURL,
		TransportMode: grant.TransportMode,
		Method:        method,
		Headers:       grant.Headers,
		ExpiresAt:     grant.ExpiresAt.UnixMilli(),
	}, nil
}

func (m MultipartService) PresignPartsBatch(ctx context.Context, owner, uploadID string, partNumbers []int32) ([]api.PartGrant, error) {
	maxBatch := m.policy().MaxBatchSignParts
	if maxBatch <= 0 {
		maxBatch = 50
	}
	if len(partNumbers) == 0 || len(partNumbers) > maxBatch {
		return nil, fmt.Errorf("partNumbers length must be between 1 and %d", maxBatch)
	}
	seen := make(map[int32]struct{}, len(partNumbers))
	for _, pn := range partNumbers {
		if pn < 1 || pn > 10000 {
			return nil, errors.New("partNumber must be between 1 and 10000")
		}
		if _, dup := seen[pn]; dup {
			return nil, errors.New("duplicate partNumber in batch")
		}
		seen[pn] = struct{}{}
	}
	if m.Objects == nil {
		return nil, objectstore.ErrUnavailable
	}
	sess, found, err := m.Store.FindMultipartSession(ctx, uploadID)
	if err != nil {
		return nil, err
	}
	if !found || sess.Status != "open" {
		return nil, objectstore.ErrNotFound
	}
	if sess.Owner != owner {
		return nil, objectstore.ErrOwnershipMismatch
	}
	grantsMap, err := objectstore.PresignPartsBatch(ctx, m.Objects, sess.ObjectKey, sess.ProviderUploadID, partNumbers, m.partTTL())
	if err != nil {
		return nil, err
	}
	out := make([]api.PartGrant, 0, len(partNumbers))
	for _, pn := range partNumbers {
		g, ok := grantsMap[pn]
		if !ok {
			return nil, fmt.Errorf("missing signed grant for part %d", pn)
		}
		method := g.Method
		if method == "" {
			method = "PUT"
		}
		out = append(out, api.PartGrant{
			PartNumber:    pn,
			UploadURL:     g.URL,
			RelayURL:      g.RelayURL,
			TransportMode: g.TransportMode,
			Method:        method,
			Headers:       g.Headers,
			ExpiresAt:     g.ExpiresAt.UnixMilli(),
		})
	}
	return out, nil
}

type ImageProcessPayload struct {
	AssetKey          string  `json:"assetKey"`
	Owner             string  `json:"owner"`
	Purpose           string  `json:"purpose"`
	ExtractEXIF       bool    `json:"extractExif,omitempty"`
	StripGPS          bool    `json:"stripGps,omitempty"`
	ExtractPalette    bool    `json:"extractPalette,omitempty"`
	PaletteMaxColors  int     `json:"paletteMaxColors,omitempty"`
	ScrubOriginalEXIF bool    `json:"scrubOriginalExif,omitempty"`
	WatermarkEnabled  bool    `json:"watermarkEnabled,omitempty"`
	WatermarkText     string  `json:"watermarkText,omitempty"`
	WatermarkOpacity  float64 `json:"watermarkOpacity,omitempty"`
}

func (m MultipartService) CompleteMultipart(ctx context.Context, owner, uploadID string, parts []api.CompletedPartInput) (api.CompletedUpload, error) {
	if m.Objects == nil {
		return api.CompletedUpload{}, objectstore.ErrUnavailable
	}
	sess, found, err := m.Store.FindMultipartSession(ctx, uploadID)
	if err != nil {
		return api.CompletedUpload{}, err
	}
	if !found || sess.Status != "open" {
		return api.CompletedUpload{}, objectstore.ErrNotFound
	}
	if sess.Owner != owner {
		return api.CompletedUpload{}, objectstore.ErrOwnershipMismatch
	}
	converted := make([]objectstore.CompletedPart, 0, len(parts))
	for _, p := range parts {
		converted = append(converted, objectstore.CompletedPart{PartNumber: p.PartNumber, ETag: p.ETag})
	}
	info, err := m.Objects.CompleteMultipart(ctx, sess.ObjectKey, sess.ProviderUploadID, converted)
	if err != nil {
		return api.CompletedUpload{}, err
	}
	actualSize := info.Size
	hInfo, hErr := m.Objects.HeadObject(ctx, sess.ObjectKey)
	if hErr == nil {
		if hInfo.Size > actualSize {
			actualSize = hInfo.Size
		}
		if info.ETag == "" {
			info.ETag = hInfo.ETag
		}
	}
	info.Size = actualSize

	var maxFileBytes int64
	var expectedCategory string
	if isImagePurpose(sess.Purpose) {
		expectedCategory = "image"
	} else if sess.Purpose == "video-stream" || sess.Purpose == "moment-live-video" {
		expectedCategory = "video"
	} else if sess.Purpose == "article-attachment" {
		expectedCategory = "attachment"
	}
	if cat := mimeCategory(sess.ContentType); cat != "" && expectedCategory == "" {
		expectedCategory = cat
	}
	tier := m.Tier.ResolveOwnerTier(ctx, sess.Owner)
	if eff, ok := m.policy().ResolveForTier(sess.Purpose, tier); ok {
		if eff.MaxFileBytes > 0 {
			maxFileBytes = eff.MaxFileBytes
		}
		if expectedCategory == "" {
			expectedCategory = inferSingleMIMECategory(eff.AllowedMIMEs)
		}
	}
	if (sess.DeclaredBytes > 0 && actualSize > sess.DeclaredBytes) || (maxFileBytes > 0 && actualSize > maxFileBytes) {
		purgeOversizedObject(ctx, m.Objects, sess.ObjectKey)
		_, _ = m.Store.MarkMultipartStatus(ctx, uploadID, "open", "aborted") // Best-effort session abort after oversized object purge.
		abortReservation(ctx, m.Store, sess.ObjectKey)
		return api.CompletedUpload{}, api.NewFileQuotaError(ctx)
	}
	if expectedCategory != "" {
		header, getErr := readObjectMagicHeader(ctx, m.Objects, sess.ObjectKey)
		if getErr != nil {
			if !(errors.Is(hErr, objectstore.ErrNotFound) && errors.Is(getErr, objectstore.ErrNotFound)) {
				return api.CompletedUpload{}, getErr
			}
		} else if !matchesMagicBytesCategory(header, expectedCategory, sess.ContentType, isRichImagePurpose(sess.Purpose)) {
			purgeOversizedObject(ctx, m.Objects, sess.ObjectKey)
			_, _ = m.Store.MarkMultipartStatus(ctx, uploadID, "open", "aborted")
			abortReservation(ctx, m.Store, sess.ObjectKey)
			return api.CompletedUpload{}, api.ErrUnsupportedMediaType
		}
	}

	if _, err := m.Store.MarkMultipartStatus(ctx, uploadID, "open", "completed"); err != nil {
		return api.CompletedUpload{}, err
	}
	if isImagePurpose(sess.Purpose) && m.Enqueuer != nil {
		payload, _ := json.Marshal(ImageProcessPayload{AssetKey: sess.ObjectKey, Owner: sess.Owner, Purpose: sess.Purpose})
		// Best-effort async derivative generation; raw asset remains usable immediately.
		_, _ = m.Enqueuer.Enqueue(ctx, jobs.Request{
			Queue:     jobs.QueueMedia,
			Kind:      JobKindProcessImage,
			DedupeKey: "imgproc:" + sess.ObjectKey,
			Payload:   payload,
		})
	}
	return api.CompletedUpload{
		UploadID: uploadID,
		AssetKey: sess.ObjectKey,
		ETag:     info.ETag,
		Size:     info.Size,
	}, nil
}

func (m MultipartService) AbortMultipart(ctx context.Context, owner, uploadID string) error {
	if m.Objects == nil {
		return objectstore.ErrUnavailable
	}
	sess, found, err := m.Store.FindMultipartSession(ctx, uploadID)
	if err != nil {
		return err
	}
	if !found || sess.Status != "open" {
		return objectstore.ErrNotFound
	}
	if sess.Owner != owner {
		return objectstore.ErrOwnershipMismatch
	}
	if err := m.Objects.AbortMultipart(ctx, sess.ObjectKey, sess.ProviderUploadID); err != nil {
		return err
	}
	_, err = m.Store.MarkMultipartStatus(ctx, uploadID, "open", "aborted")
	abortReservation(ctx, m.Store, sess.ObjectKey)
	return err
}

func applyImageProcessDefaults(p *ImageProcessPayload, rawFields map[string]json.RawMessage) {
	if !isRichImagePurpose(p.Purpose) {
		return
	}
	hasField := func(name string) bool {
		for k, v := range rawFields {
			if strings.EqualFold(k, name) && !bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
				return true
			}
		}
		return false
	}
	if !p.ExtractEXIF && !hasField("extractExif") {
		p.ExtractEXIF = true
	}
	if !p.StripGPS && !hasField("stripGps") {
		p.StripGPS = true
	}
	if !p.ExtractPalette && !hasField("extractPalette") {
		p.ExtractPalette = true
	}
	if p.PaletteMaxColors == 0 && !hasField("paletteMaxColors") {
		p.PaletteMaxColors = 5
	}
}

func imageContentType(ext string) string {
	switch strings.ToLower(ext) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".avif":
		return "image/avif"
	case ".gif":
		return "image/gif"
	default:
		return "application/octet-stream"
	}
}

func toAPIEXIF(in *mediaproc.EXIFMetadata) *api.AssetEXIF {
	if in == nil {
		return nil
	}
	return &api.AssetEXIF{
		Make:         in.Make,
		Model:        in.Model,
		LensModel:    in.LensModel,
		FocalLength:  in.FocalLength,
		Aperture:     in.Aperture,
		ExposureTime: in.ExposureTime,
		ISO:          in.ISO,
		TakenAt:      in.TakenAt,
		Orientation:  in.Orientation,
		ColorSpace:   in.ColorSpace,
		HasGPS:       in.HasGPS,
		GPSScrubbed:  in.GPSScrubbed,
	}
}

// ImageProcessHandler handles async image derivative generation (EXIF, palette, scrubbing, BlurHash, AVIF/WebP).
func ImageProcessHandler(st api.MetadataStore, objects objectstore.Store, proc mediaproc.Processor, clk clock.Source) jobs.HandlerSpec {
	return ImageProcessHandlerWithQuota(st, objects, proc, clk, nil, api.TierResolver{})
}

// ImageProcessHandlerWithQuota enforces post-upload object size bounds against reservation and user-tier quotas before processing.
func ImageProcessHandlerWithQuota(st api.MetadataStore, objects objectstore.Store, proc mediaproc.Processor, clk clock.Source, uploadPolicy func() quota.UploadPolicy, tierResolver api.TierResolver) jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    "assets.process-image",
		Queue: jobs.QueueMedia,
		Kind:  JobKindProcessImage,
		Lease: 5 * time.Minute,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			if objects == nil || proc == nil {
				return mediaproc.ErrUnavailable
			}
			if st == nil {
				return errors.New("asset metadata store unavailable")
			}
			var p ImageProcessPayload
			if err := json.Unmarshal(job.Payload, &p); err != nil {
				return fmt.Errorf("decode image job payload: %w", err)
			}
			var rawFields map[string]json.RawMessage
			if err := json.Unmarshal(job.Payload, &rawFields); err != nil {
				return fmt.Errorf("decode image job payload fields: %w", err)
			}
			if strings.TrimSpace(p.AssetKey) == "" {
				return errors.New("image job payload missing assetKey")
			}
			applyImageProcessDefaults(&p, rawFields)

			var maxAllowed int64
			pol := quota.DefaultUploadPolicy()
			if uploadPolicy != nil {
				pol = uploadPolicy()
			}
			if p.Purpose != "" {
				tier := tierResolver.ResolveOwnerTier(ctx, p.Owner)
				if eff, ok := pol.ResolveForTier(p.Purpose, tier); ok && eff.MaxFileBytes > 0 {
					maxAllowed = eff.MaxFileBytes
				}
			}
			if qj, ok := st.(api.DailyQuotaJournal); ok {
				if res, found, lErr := qj.LookupReservation(ctx, p.AssetKey); lErr == nil && found && res.DeclaredBytes != nil && *res.DeclaredBytes > 0 {
					if maxAllowed == 0 || *res.DeclaredBytes < maxAllowed {
						maxAllowed = *res.DeclaredBytes
					}
				}
			}

			workDir, err := os.MkdirTemp("", "dokidoki-imgproc-*")
			if err != nil {
				return err
			}
			defer func() {
				// Best-effort temp scratch cleanup after image job exits.
				_ = os.RemoveAll(workDir)
			}()
			got, err := objects.GetObject(ctx, objectstore.GetInput{Key: p.AssetKey})
			if err != nil {
				return err
			}
			if maxAllowed > 0 && got.Info.Size > maxAllowed {
				_ = got.Body.Close() // Close oversized source stream before purging object.
				purgeOversizedObject(ctx, objects, p.AssetKey)
				abortReservation(ctx, st, p.AssetKey)
				return api.NewFileQuotaError(ctx)
			}
			inPath := filepath.Join(workDir, "source")
			f, err := os.Create(inPath)
			if err != nil {
				_ = got.Body.Close() // Closing unread stream before returning file-create error.
				return err
			}
			var srcReader io.Reader = got.Body
			if maxAllowed > 0 {
				srcReader = io.LimitReader(got.Body, maxAllowed+1)
			}
			copiedBytes, copyErr := io.Copy(f, srcReader)
			closeBodyErr := got.Body.Close()
			closeFileErr := f.Close()
			if copyErr != nil || closeBodyErr != nil || closeFileErr != nil {
				return errors.Join(copyErr, closeBodyErr, closeFileErr)
			}
			if maxAllowed > 0 && copiedBytes > maxAllowed {
				purgeOversizedObject(ctx, objects, p.AssetKey)
				abortReservation(ctx, st, p.AssetKey)
				return api.NewFileQuotaError(ctx)
			}
			outDir := filepath.Join(workDir, "out")
			if err := os.MkdirAll(outDir, 0o700); err != nil {
				return err
			}
			res, err := proc.ProcessImage(ctx, mediaproc.ImageRequest{
				InputPath: inPath,
				OutputDir: outDir,
				Sizes: []mediaproc.ImageSizeSpec{
					{Preset: "thumb", MaxWidth: 400, MaxHeight: 400, Format: "webp", Quality: 80},
					{Preset: "medium", MaxWidth: 1280, MaxHeight: 1280, Format: "webp", Quality: 82},
					{Preset: "large", MaxWidth: 2048, MaxHeight: 2048, Format: "avif", Quality: 75},
				},
				Watermark: mediaproc.WatermarkSpec{
					Enabled: p.WatermarkEnabled,
					Text:    p.WatermarkText,
					Opacity: p.WatermarkOpacity,
				},
				ExtractEXIF:       p.ExtractEXIF,
				StripGPS:          p.StripGPS,
				ExtractPalette:    p.ExtractPalette,
				PaletteMaxColors:  p.PaletteMaxColors,
				ScrubOriginalEXIF: p.ScrubOriginalEXIF,
			})
			if err != nil {
				return err
			}
			variants := make([]api.ImageVariantRecord, len(res.Variants))
			g, gCtx := errgroup.WithContext(ctx)
			g.SetLimit(4)
			for idx, variantSpec := range res.Variants {
				i, v := idx, variantSpec
				g.Go(func() error {
					vf, openErr := os.Open(v.Path)
					if openErr != nil {
						return openErr
					}
					key := fmt.Sprintf("variants/%s/%s.%s", p.AssetKey, v.Preset, v.Format)
					ct := "image/" + v.Format
					_, putErr := objects.PutObject(gCtx, objectstore.PutInput{
						Key:          key,
						Body:         vf,
						Size:         v.Bytes,
						ContentType:  ct,
						CacheControl: "public, max-age=31536000, immutable",
					})
					closeErr := vf.Close()
					if putErr != nil || closeErr != nil {
						return errors.Join(putErr, closeErr)
					}
					variants[i] = api.ImageVariantRecord{
						Preset: v.Preset,
						Format: v.Format,
						Width:  v.Width,
						Height: v.Height,
						Key:    key,
						Bytes:  v.Bytes,
					}
					return nil
				})
			}
			if err := g.Wait(); err != nil {
				return err
			}

			var scrubbedKey string
			exifScrubbed := res.EXIFScrubbed
			if res.ScrubbedOriginalPath != "" {
				sf, err := os.Open(res.ScrubbedOriginalPath)
				if err != nil {
					return err
				}
				fi, statErr := sf.Stat()
				if statErr != nil {
					return errors.Join(statErr, sf.Close())
				}
				ext := filepath.Ext(res.ScrubbedOriginalPath)
				scrubbedKey = fmt.Sprintf("variants/%s/scrubbed%s", p.AssetKey, ext)
				_, putErr := objects.PutObject(ctx, objectstore.PutInput{
					Key:          scrubbedKey,
					Body:         sf,
					Size:         fi.Size(),
					ContentType:  imageContentType(ext),
					CacheControl: "public, max-age=31536000, immutable",
				})
				closeErr := sf.Close()
				if putErr != nil || closeErr != nil {
					return errors.Join(putErr, closeErr)
				}
				exifScrubbed = true
			}

			return st.UpsertExtendedMetadata(ctx, api.AssetExtendedMetadata{
				AssetKey:       p.AssetKey,
				Owner:          p.Owner,
				Purpose:        p.Purpose,
				Width:          res.Width,
				Height:         res.Height,
				BlurHash:       res.BlurHash,
				Status:         "ready",
				Variants:       variants,
				UpdatedAt:      clock.Now(clk).UnixMilli(),
				EXIF:           toAPIEXIF(res.EXIF),
				DominantColors: slices.Clone(res.DominantColors),
				EXIFScrubbed:   exifScrubbed,
				ScrubbedKey:    scrubbedKey,
			})
		},
	}
}
