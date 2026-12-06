package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/mediaedge/internal/locales"
)

type Guard interface {
	Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type MultipartSession = struct {
	UploadID  string
	AssetKey  string
	Purpose   string
	ExpiresAt int64
}

type PartGrant = struct {
	PartNumber int32
	UploadURL  string
	Method     string
	Headers    map[string]string
	ExpiresAt  int64
}

type CompletedPartInput = struct {
	PartNumber int32
	ETag       string
}

type CompletedUpload = struct {
	UploadID string
	AssetKey string
	ETag     string
	Size     int64
}

type MultipartManager interface {
	InitMultipart(ctx context.Context, owner, purpose, contentType string, declaredBytes int64) (MultipartSession, error)
	PresignPart(ctx context.Context, owner, uploadID string, partNumber int32) (PartGrant, error)
	CompleteMultipart(ctx context.Context, owner, uploadID string, parts []CompletedPartInput) (CompletedUpload, error)
	AbortMultipart(ctx context.Context, owner, uploadID string) error
}

type ImageVariantRecord = struct {
	Preset string
	Format string
	Width  int
	Height int
	Key    string
	Bytes  int64
}

type AssetMetadata = struct {
	AssetKey  string
	Owner     string
	Purpose   string
	Width     int
	Height    int
	BlurHash  string
	Status    string
	Variants  []ImageVariantRecord
	UpdatedAt int64
}

type MetadataReader interface {
	GetMetadata(ctx context.Context, assetKey string) (AssetMetadata, bool, error)
}

type LocalTokens interface {
	VerifyAndWriteUpload(ctx context.Context, token string, r io.Reader, size int64) (etag string, written int64, err error)
	VerifyDownload(token string) (key, contentType, disposition string, err error)
}

type Handler struct {
	auth        Guard
	resp        transport.Responder
	multipart   MultipartManager
	metadata    MetadataReader
	objects     objectstore.Store
	localTokens LocalTokens
	admission   admission.Policy
}

func NewHandler(auth Guard, resp transport.Responder, mp MultipartManager, meta MetadataReader, obj objectstore.Store, lt LocalTokens, adm admission.Policy) *Handler {
	return &Handler{
		auth:        auth,
		resp:        resp,
		multipart:   mp,
		metadata:    meta,
		objects:     obj,
		localTokens: lt,
		admission:   adm,
	}
}

type initMultipartReq struct {
	Purpose       string `json:"purpose"`
	ContentType   string `json:"contentType"`
	FileSizeBytes int64  `json:"fileSizeBytes"`
}

type initMultipartResp struct {
	UploadID  string `json:"uploadId"`
	AssetKey  string `json:"assetKey"`
	Purpose   string `json:"purpose"`
	ExpiresAt string `json:"expiresAt"`
}

type partReq struct {
	PartNumber int32 `json:"partNumber"`
}

type partResp struct {
	PartNumber int32             `json:"partNumber"`
	UploadURL  string            `json:"uploadUrl"`
	Method     string            `json:"method"`
	Headers    map[string]string `json:"headers,omitempty"`
	ExpiresAt  string            `json:"expiresAt"`
}

type completePartDTO struct {
	PartNumber int32  `json:"partNumber"`
	ETag       string `json:"etag"`
}

type completeReq struct {
	Parts []completePartDTO `json:"parts"`
}

type completeResp struct {
	UploadID  string `json:"uploadId"`
	AssetKey  string `json:"assetKey"`
	ETag      string `json:"etag"`
	SizeBytes int64  `json:"sizeBytes"`
}

type directUploadResp struct {
	ETag      string `json:"etag"`
	SizeBytes int64  `json:"sizeBytes"`
}

type variantDTO struct {
	Preset string `json:"preset"`
	Format string `json:"format"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Key    string `json:"key"`
	Bytes  int64  `json:"bytes"`
}

type assetMetadataResp struct {
	AssetKey  string       `json:"assetKey"`
	Purpose   string       `json:"purpose"`
	Width     int          `json:"width"`
	Height    int          `json:"height"`
	BlurHash  string       `json:"blurhash"`
	Status    string       `json:"status"`
	Variants  []variantDTO `json:"variants"`
	UpdatedAt string       `json:"updatedAt"`
}

func (h *Handler) InitMultipart() http.HandlerFunc {
	return h.auth.RequireActiveSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		var req initMultipartReq
		if !h.resp.Decode(w, r, &req) {
			return
		}
		if strings.TrimSpace(req.Purpose) == "" || req.FileSizeBytes <= 0 {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "mediaedge.invalid_request", nil)
			return
		}
		release, originOK, allowed, retryAfter := admission.BeginSigningWithRetry(r.Context(), h.admission, admission.VerifiedUUID(p.AccountID))
		if !originOK || !allowed {
			if retryAfter < 1 {
				retryAfter = 1
			}
			transport.WriteRetryAfterError(h.resp, w, r, locales.Catalog(), http.StatusTooManyRequests, retryAfter, "mediaedge.signing_denied", nil)
			return
		}
		defer release()
		sess, err := h.multipart.InitMultipart(r.Context(), p.AccountID, req.Purpose, req.ContentType, req.FileSizeBytes)
		if err != nil {
			h.writeMultipartError(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		h.resp.Created(w, r, initMultipartResp{
			UploadID:  sess.UploadID,
			AssetKey:  sess.AssetKey,
			Purpose:   sess.Purpose,
			ExpiresAt: time.UnixMilli(sess.ExpiresAt).UTC().Format(time.RFC3339),
		})
	})
}

func (h *Handler) PresignPart() http.HandlerFunc {
	return h.auth.RequireActiveSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		uploadID := chi.URLParam(r, "uploadId")
		var req partReq
		if !h.resp.Decode(w, r, &req) {
			return
		}
		if uploadID == "" || req.PartNumber < 1 || req.PartNumber > 10000 {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "mediaedge.invalid_request", nil)
			return
		}
		grant, err := h.multipart.PresignPart(r.Context(), p.AccountID, uploadID, req.PartNumber)
		if err != nil {
			h.writeMultipartError(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		h.resp.Created(w, r, partResp{
			PartNumber: grant.PartNumber,
			UploadURL:  grant.UploadURL,
			Method:     grant.Method,
			Headers:    grant.Headers,
			ExpiresAt:  time.UnixMilli(grant.ExpiresAt).UTC().Format(time.RFC3339),
		})
	})
}

func (h *Handler) CompleteMultipart() http.HandlerFunc {
	return h.auth.RequireActiveSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		uploadID := chi.URLParam(r, "uploadId")
		var req completeReq
		if !h.resp.Decode(w, r, &req) {
			return
		}
		if uploadID == "" || len(req.Parts) == 0 {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "mediaedge.invalid_request", nil)
			return
		}
		parts := make([]CompletedPartInput, 0, len(req.Parts))
		for _, item := range req.Parts {
			parts = append(parts, CompletedPartInput{PartNumber: item.PartNumber, ETag: item.ETag})
		}
		res, err := h.multipart.CompleteMultipart(r.Context(), p.AccountID, uploadID, parts)
		if err != nil {
			h.writeMultipartError(w, r, err)
			return
		}
		h.resp.OK(w, r, completeResp{
			UploadID:  res.UploadID,
			AssetKey:  res.AssetKey,
			ETag:      res.ETag,
			SizeBytes: res.Size,
		})
	})
}

func (h *Handler) AbortMultipart() http.HandlerFunc {
	return h.auth.RequireActiveSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		uploadID := chi.URLParam(r, "uploadId")
		if uploadID == "" {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusBadRequest, "mediaedge.invalid_request", nil)
			return
		}
		if err := h.multipart.AbortMultipart(r.Context(), p.AccountID, uploadID); err != nil {
			h.writeMultipartError(w, r, err)
			return
		}
		h.resp.NoContent(w, r)
	})
}

func (h *Handler) DirectUpload() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := chi.URLParam(r, "token")
		if token == "" || h.localTokens == nil {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusUnauthorized, "mediaedge.invalid_token", nil)
			return
		}
		rc := http.NewResponseController(w)
		// Best-effort deadline extension for streaming local part uploads; unsupported ResponseWriters keep default deadlines.
		_ = rc.SetReadDeadline(time.Now().Add(5 * time.Minute))
		_ = rc.SetWriteDeadline(time.Now().Add(5 * time.Minute)) // Matching write deadline for upload response.
		etag, written, err := h.localTokens.VerifyAndWriteUpload(r.Context(), token, r.Body, r.ContentLength)
		if err != nil {
			if errors.Is(err, objectstore.ErrUnavailable) {
				transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusServiceUnavailable, "mediaedge.unavailable", nil)
				return
			}
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusUnauthorized, "mediaedge.invalid_token", nil)
			return
		}
		w.Header().Set("ETag", etag)
		h.resp.OK(w, r, directUploadResp{ETag: etag, SizeBytes: written})
	}
}

func (h *Handler) DownloadObject() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := chi.URLParam(r, "token")
		if token == "" || h.localTokens == nil || h.objects == nil {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusUnauthorized, "mediaedge.invalid_token", nil)
			return
		}
		key, contentType, disposition, err := h.localTokens.VerifyDownload(token)
		if err != nil {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusUnauthorized, "mediaedge.invalid_token", nil)
			return
		}
		rc := http.NewResponseController(w)
		// Best-effort deadline extension for streaming media range downloads.
		_ = rc.SetWriteDeadline(time.Now().Add(5 * time.Minute))
		var startPtr, endPtr *int64
		if rangeHdr := r.Header.Get("Range"); strings.HasPrefix(rangeHdr, "bytes=") {
			if s, e, ok := parseSingleByteRange(strings.TrimPrefix(rangeHdr, "bytes=")); ok {
				startPtr, endPtr = s, e
			}
		}
		got, err := h.objects.GetObject(r.Context(), objectstore.GetInput{Key: key, Start: startPtr, End: endPtr})
		if err != nil {
			if errors.Is(err, objectstore.ErrNotFound) {
				transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusNotFound, "mediaedge.not_found", nil)
				return
			}
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusServiceUnavailable, "mediaedge.unavailable", nil)
			return
		}
		defer func() {
			// Stream body close error after transmission cannot alter HTTP status.
			_ = got.Body.Close()
		}()
		if contentType == "" {
			contentType = got.Info.ContentType
		}
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Accept-Ranges", "bytes")
		if got.Info.ETag != "" {
			w.Header().Set("ETag", got.Info.ETag)
		}
		if disposition != "" {
			w.Header().Set("Content-Disposition", disposition)
		}
		if got.ContentLength > 0 {
			w.Header().Set("Content-Length", strconv.FormatInt(got.ContentLength, 10))
		}
		if got.ContentRange != "" {
			w.Header().Set("Content-Range", got.ContentRange)
			w.WriteHeader(http.StatusPartialContent)
		} else {
			w.WriteHeader(http.StatusOK)
		}
		// Client disconnects mid-stream are expected for range video playback.
		_, _ = io.Copy(w, got.Body)
	}
}

func (h *Handler) GetAssetMetadata() http.HandlerFunc {
	return h.auth.Optional(func(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
		key := chi.URLParam(r, "assetKey")
		if key == "" {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusBadRequest, "mediaedge.invalid_request", nil)
			return
		}
		meta, found, err := h.metadata.GetMetadata(r.Context(), key)
		if err != nil {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusServiceUnavailable, "mediaedge.unavailable", nil)
			return
		}
		if !found {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusNotFound, "mediaedge.not_found", nil)
			return
		}
		variants := make([]variantDTO, 0, len(meta.Variants))
		for _, v := range meta.Variants {
			variants = append(variants, variantDTO{
				Preset: v.Preset,
				Format: v.Format,
				Width:  v.Width,
				Height: v.Height,
				Key:    v.Key,
				Bytes:  v.Bytes,
			})
		}
		h.resp.OK(w, r, assetMetadataResp{
			AssetKey:  meta.AssetKey,
			Purpose:   meta.Purpose,
			Width:     meta.Width,
			Height:    meta.Height,
			BlurHash:  meta.BlurHash,
			Status:    meta.Status,
			Variants:  variants,
			UpdatedAt: time.UnixMilli(meta.UpdatedAt).UTC().Format(time.RFC3339),
		})
	})
}

func (h *Handler) writeMultipartError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, objectstore.ErrNotFound):
		transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusNotFound, "mediaedge.not_found", nil)
	case errors.Is(err, objectstore.ErrUnavailable):
		transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusServiceUnavailable, "mediaedge.unavailable", nil)
	case errors.Is(err, objectstore.ErrOwnershipMismatch):
		transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusForbidden, "mediaedge.forbidden", nil)
	default:
		transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "mediaedge.invalid_request", nil)
	}
}

func parseSingleByteRange(spec string) (*int64, *int64, bool) {
	if strings.Contains(spec, ",") {
		return nil, nil, false
	}
	left, right, ok := strings.Cut(spec, "-")
	if !ok {
		return nil, nil, false
	}
	var startPtr, endPtr *int64
	if left != "" {
		v, err := strconv.ParseInt(strings.TrimSpace(left), 10, 64)
		if err != nil || v < 0 {
			return nil, nil, false
		}
		startPtr = &v
	}
	if right != "" {
		v, err := strconv.ParseInt(strings.TrimSpace(right), 10, 64)
		if err != nil || v < 0 {
			return nil, nil, false
		}
		endPtr = &v
	}
	if startPtr == nil && endPtr == nil {
		return nil, nil, false
	}
	return startPtr, endPtr, true
}
