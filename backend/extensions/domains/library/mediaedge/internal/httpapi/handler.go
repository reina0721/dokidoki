package httpapi

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/mediaedge/internal/locales"
)

type Guard interface {
	Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc
	RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
	RequirePermission(permission string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type MultipartSession = struct {
	UploadID  string
	AssetKey  string
	Purpose   string
	ExpiresAt int64
}

type PartGrant = struct {
	PartNumber    int32
	UploadURL     string
	RelayURL      string
	TransportMode string
	Method        string
	Headers       map[string]string
	ExpiresAt     int64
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

type UploadedPartInfo = struct {
	PartNumber int32
	ETag       string
	Size       int64
}

type MultipartUploadStatus = struct {
	UploadID      string
	AssetKey      string
	Purpose       string
	ContentType   string
	DeclaredBytes int64
	Status        string
	Parts         []UploadedPartInfo
	ExpiresAt     int64
}

type MultipartManager interface {
	InitMultipart(ctx context.Context, owner, purpose, contentType string, declaredBytes int64) (MultipartSession, error)
	GetMultipartStatus(ctx context.Context, owner, uploadID string) (MultipartUploadStatus, error)
	PresignPart(ctx context.Context, owner, uploadID string, partNumber int32) (PartGrant, error)
	PresignPartsBatch(ctx context.Context, owner, uploadID string, partNumbers []int32) ([]PartGrant, error)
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

type AccountSummary = domain.AccountSummary

type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
}

type Handler struct {
	auth         Guard
	resp         transport.Responder
	multipart    MultipartManager
	metadata     MetadataReader
	objects      objectstore.Store
	localTokens  LocalTokens
	admission    admission.Policy
	accounts     AccountDirectory
	entitlements entitlement.Evaluator
	uploadPolicy func() quota.UploadPolicy
}

func NewHandler(auth Guard, resp transport.Responder, mp MultipartManager, meta MetadataReader, obj objectstore.Store, lt LocalTokens, adm admission.Policy) *Handler {
	return &Handler{
		auth:         auth,
		resp:         resp,
		multipart:    mp,
		metadata:     meta,
		objects:      obj,
		localTokens:  lt,
		admission:    adm,
		uploadPolicy: quota.BindUploadPolicy(nil),
	}
}

func (h *Handler) WithRuntimeConfig(reader runtimecfg.Reader) *Handler {
	h.uploadPolicy = quota.BindUploadPolicy(reader)
	return h
}

func (h *Handler) WithTierResolvers(accounts AccountDirectory, entitlements entitlement.Evaluator) *Handler {
	h.accounts = accounts
	h.entitlements = entitlements
	return h
}

func (h *Handler) resolveTier(ctx context.Context, p *access.Principal) string {
	if p == nil || p.AccountID == "" {
		return quota.TierMember
	}
	var roles []string
	if h.accounts != nil {
		if acc, found, err := h.accounts.ByAccountID(ctx, p.AccountID); err == nil && found {
			roles = append(roles, acc.Roles...)
		}
	}
	if h.entitlements != nil {
		if pol, err := h.entitlements.GetPlaybackPolicy(ctx, p.AccountID, "", ""); err == nil && pol.IsVIP {
			roles = append(roles, quota.TierVIP)
		}
	}
	return quota.ClassifyTier(roles)
}

func (h *Handler) policy() quota.UploadPolicy {
	if h.uploadPolicy != nil {
		return h.uploadPolicy()
	}
	return quota.DefaultUploadPolicy()
}

type uploadPolicyResp struct {
	Tier                     string                                 `json:"tier"`
	UploadTransportMode      string                                 `json:"uploadTransportMode"`
	DefaultPartSizeBytes     int64                                  `json:"defaultPartSizeBytes"`
	MaxBatchSignParts        int                                    `json:"maxBatchSignParts"`
	StreamIdleTimeoutSeconds int                                    `json:"streamIdleTimeoutSeconds"`
	Purposes                 map[string]quota.EffectivePurposeQuota `json:"purposes"`
}

type initMultipartReq struct {
	Purpose       string `json:"purpose"`
	ContentType   string `json:"contentType"`
	FileSizeBytes int64  `json:"fileSizeBytes"`
}

type initMultipartResp struct {
	UploadID          string `json:"uploadId"`
	AssetKey          string `json:"assetKey"`
	Purpose           string `json:"purpose"`
	PartSizeBytes     int64  `json:"partSizeBytes"`
	MaxBatchSignParts int    `json:"maxBatchSignParts"`
	ExpiresAt         string `json:"expiresAt"`
}

type partReq struct {
	PartNumber int32 `json:"partNumber"`
}

type batchPartsReq struct {
	PartNumbers []int32 `json:"partNumbers"`
}

type partResp struct {
	PartNumber    int32             `json:"partNumber"`
	UploadURL     string            `json:"uploadUrl"`
	RelayURL      string            `json:"relayUrl,omitempty"`
	TransportMode string            `json:"transportMode,omitempty"`
	Method        string            `json:"method"`
	Headers       map[string]string `json:"headers,omitempty"`
	ExpiresAt     string            `json:"expiresAt"`
}

type batchPartsResp struct {
	Items []partResp `json:"items"`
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

type uploadedPartDTO struct {
	PartNumber int32  `json:"partNumber"`
	ETag       string `json:"etag"`
	SizeBytes  int64  `json:"sizeBytes"`
}

type multipartStatusResp struct {
	UploadID          string            `json:"uploadId"`
	AssetKey          string            `json:"assetKey"`
	Purpose           string            `json:"purpose"`
	ContentType       string            `json:"contentType,omitempty"`
	FileSizeBytes     int64             `json:"fileSizeBytes"`
	PartSizeBytes     int64             `json:"partSizeBytes"`
	MaxBatchSignParts int               `json:"maxBatchSignParts"`
	Status            string            `json:"status"`
	Parts             []uploadedPartDTO `json:"parts"`
	ExpiresAt         string            `json:"expiresAt"`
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

func (h *Handler) GetUploadPolicy() http.HandlerFunc {
	return h.auth.Optional(func(w http.ResponseWriter, r *http.Request, p *access.Principal) {
		tier := h.resolveTier(r.Context(), p)
		pol := h.policy()
		defaultPart := pol.DefaultPartSizeBytes
		if defaultPart <= 0 {
			defaultPart = 8 * quota.MiB
		}
		maxBatch := pol.MaxBatchSignParts
		if maxBatch <= 0 {
			maxBatch = 50
		}
		idleSec := pol.StreamIdleTimeoutSeconds
		if idleSec <= 0 {
			idleSec = 60
		}
		w.Header().Set("Cache-Control", "no-store")
		h.resp.OK(w, r, uploadPolicyResp{
			Tier:                     tier,
			UploadTransportMode:      h.effectiveGlobalTransportMode(pol),
			DefaultPartSizeBytes:     defaultPart,
			MaxBatchSignParts:        maxBatch,
			StreamIdleTimeoutSeconds: idleSec,
			Purposes:                 pol.ResolveAllForTier(tier),
		})
	})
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
		pol := h.policy()
		tier := h.resolveTier(r.Context(), &p)
		eff, ok := pol.ResolveForTier(req.Purpose, tier)
		if !ok {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "mediaedge.invalid_request", nil)
			return
		}
		if strings.TrimSpace(req.ContentType) != "" && !eff.AllowsMIME(req.ContentType) {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "mediaedge.unsupported_media_type", nil)
			return
		}
		if eff.MaxFileBytes > 0 && req.FileSizeBytes > eff.MaxFileBytes {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusRequestEntityTooLarge, "mediaedge.file_too_large", nil)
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
		maxBatch := pol.MaxBatchSignParts
		if maxBatch <= 0 {
			maxBatch = 50
		}
		w.Header().Set("Cache-Control", "no-store")
		h.resp.Created(w, r, initMultipartResp{
			UploadID:          sess.UploadID,
			AssetKey:          sess.AssetKey,
			Purpose:           sess.Purpose,
			PartSizeBytes:     eff.PartSizeBytes,
			MaxBatchSignParts: maxBatch,
			ExpiresAt:         time.UnixMilli(sess.ExpiresAt).UTC().Format(time.RFC3339),
		})
	})
}

func (h *Handler) PresignPart() http.HandlerFunc {
	return h.auth.RequireActiveSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		uploadID := r.PathValue("uploadId")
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
		h.resp.Created(w, r, h.resolvePartRespForRequest(r, grant))
	})
}

func (h *Handler) PresignPartsBatch() http.HandlerFunc {
	return h.auth.RequireActiveSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		uploadID := r.PathValue("uploadId")
		var req batchPartsReq
		if !h.resp.Decode(w, r, &req) {
			return
		}
		maxBatch := h.policy().MaxBatchSignParts
		if maxBatch <= 0 {
			maxBatch = 50
		}
		if uploadID == "" || len(req.PartNumbers) == 0 || len(req.PartNumbers) > maxBatch {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "mediaedge.invalid_request", nil)
			return
		}
		seen := make(map[int32]struct{}, len(req.PartNumbers))
		for _, pn := range req.PartNumbers {
			if pn < 1 || pn > 10000 {
				transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "mediaedge.invalid_request", nil)
				return
			}
			if _, dup := seen[pn]; dup {
				transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "mediaedge.invalid_request", nil)
				return
			}
			seen[pn] = struct{}{}
		}
		grants, err := h.multipart.PresignPartsBatch(r.Context(), p.AccountID, uploadID, req.PartNumbers)
		if err != nil {
			h.writeMultipartError(w, r, err)
			return
		}
		items := make([]partResp, 0, len(grants))
		for _, g := range grants {
			items = append(items, h.resolvePartRespForRequest(r, g))
		}
		w.Header().Set("Cache-Control", "no-store")
		h.resp.Created(w, r, batchPartsResp{Items: items})
	})
}

func (h *Handler) effectiveGlobalTransportMode(pol quota.UploadPolicy) string {
	if ti, ok := h.objects.(objectstore.TransportInspector); ok {
		if storeMode := strings.TrimSpace(ti.ConfiguredTransportMode()); storeMode != "" {
			return objectstore.NormalizeTransportMode(storeMode)
		}
	}
	return objectstore.NormalizeTransportMode(pol.UploadTransportMode)
}

func (h *Handler) resolvePartRespForRequest(r *http.Request, grant PartGrant) partResp {
	mode := strings.TrimSpace(grant.TransportMode)
	if mode == "" {
		mode = h.effectiveGlobalTransportMode(h.policy())
	} else {
		mode = objectstore.NormalizeTransportMode(mode)
	}
	uploadURL := grant.UploadURL
	relayURL := grant.RelayURL
	headers := grant.Headers
	method := grant.Method
	if method == "" {
		method = http.MethodPut
	}

	if relayURL != "" && (mode == objectstore.TransportProxy || (mode == objectstore.TransportAuto && shouldProactivelyRelayUpload(r, uploadURL))) {
		uploadURL = relayURL
		mode = objectstore.TransportProxy
		headers = nil
		method = http.MethodPut
	} else if mode == objectstore.TransportDirect {
		relayURL = ""
	}

	return partResp{
		PartNumber:    grant.PartNumber,
		UploadURL:     uploadURL,
		RelayURL:      relayURL,
		TransportMode: mode,
		Method:        method,
		Headers:       headers,
		ExpiresAt:     time.UnixMilli(grant.ExpiresAt).UTC().Format(time.RFC3339),
	}
}

func shouldProactivelyRelayUpload(r *http.Request, directURL string) bool {
	if strings.HasPrefix(directURL, "/") {
		return false
	}
	u, err := url.Parse(directURL)
	if err != nil || u.Host == "" {
		return false
	}
	// 1. HTTPS web page -> plain HTTP storage endpoint would be hard-blocked by browser Mixed-Content rules.
	reqHTTPS := r != nil && (r.TLS != nil || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https"))
	if reqHTTPS && strings.EqualFold(u.Scheme, "http") {
		return true
	}
	// 2. Internal single-label container host (e.g. http://minio:9000) is unreachable from an external browser.
	targetHost := strings.ToLower(u.Hostname())
	if targetHost != "" && net.ParseIP(targetHost) == nil && !strings.Contains(targetHost, ".") && targetHost != "localhost" {
		return true
	}
	return false
}

func (h *Handler) CompleteMultipart() http.HandlerFunc {
	return h.auth.RequireActiveSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		uploadID := r.PathValue("uploadId")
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

func (h *Handler) GetMultipartStatus() http.HandlerFunc {
	return h.auth.RequireActiveSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		uploadID := strings.TrimSpace(r.PathValue("uploadId"))
		if uploadID == "" {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusBadRequest, "mediaedge.invalid_request", nil)
			return
		}
		st, err := h.multipart.GetMultipartStatus(r.Context(), p.AccountID, uploadID)
		if err != nil {
			h.writeMultipartError(w, r, err)
			return
		}
		pol := h.policy()
		tier := h.resolveTier(r.Context(), &p)
		partSize := pol.DefaultPartSizeBytes
		if partSize <= 0 {
			partSize = 8 * quota.MiB
		}
		if eff, ok := pol.ResolveForTier(st.Purpose, tier); ok && eff.PartSizeBytes > 0 {
			partSize = eff.PartSizeBytes
		}
		maxBatch := pol.MaxBatchSignParts
		if maxBatch <= 0 {
			maxBatch = 50
		}
		parts := make([]uploadedPartDTO, 0, len(st.Parts))
		for _, item := range st.Parts {
			parts = append(parts, uploadedPartDTO{
				PartNumber: item.PartNumber,
				ETag:       item.ETag,
				SizeBytes:  item.Size,
			})
		}
		w.Header().Set("Cache-Control", "no-store")
		h.resp.OK(w, r, multipartStatusResp{
			UploadID:          st.UploadID,
			AssetKey:          st.AssetKey,
			Purpose:           st.Purpose,
			ContentType:       st.ContentType,
			FileSizeBytes:     st.DeclaredBytes,
			PartSizeBytes:     partSize,
			MaxBatchSignParts: maxBatch,
			Status:            st.Status,
			Parts:             parts,
			ExpiresAt:         time.UnixMilli(st.ExpiresAt).UTC().Format(time.RFC3339),
		})
	})
}

func (h *Handler) AbortMultipart() http.HandlerFunc {
	return h.auth.RequireActiveSession(func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		uploadID := r.PathValue("uploadId")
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

type idleDeadlineReader struct {
	src        io.Reader
	idleWindow time.Duration
	extend     func(time.Time)
	lastExtend time.Time
}

func (r *idleDeadlineReader) Read(p []byte) (int, error) {
	now := time.Now()
	if now.Sub(r.lastExtend) >= time.Second {
		r.lastExtend = now
		r.extend(now.Add(r.idleWindow))
	}
	n, err := r.src.Read(p)
	if n > 0 {
		nowAfter := time.Now()
		if nowAfter.Sub(r.lastExtend) >= time.Second {
			r.lastExtend = nowAfter
			r.extend(nowAfter.Add(r.idleWindow))
		}
	}
	return n, err
}

func (h *Handler) streamIdleWindow() time.Duration {
	sec := h.policy().StreamIdleTimeoutSeconds
	if sec < 10 {
		sec = 60
	}
	return time.Duration(sec) * time.Second
}

func (h *Handler) DirectUpload() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := r.PathValue("token")
		if token == "" || h.localTokens == nil {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusUnauthorized, "mediaedge.invalid_token", nil)
			return
		}
		rc := http.NewResponseController(w)
		idle := h.streamIdleWindow()
		extend := func(dl time.Time) {
			// Best-effort idle-resetting deadline for streaming local uploads; unsupported ResponseWriters keep default deadlines.
			_ = rc.SetReadDeadline(dl)
			_ = rc.SetWriteDeadline(dl)
		}
		extend(time.Now().Add(idle))
		body := &idleDeadlineReader{src: r.Body, idleWindow: idle, extend: extend, lastExtend: time.Now()}
		etag, written, err := h.localTokens.VerifyAndWriteUpload(r.Context(), token, body, r.ContentLength)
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
		token := r.PathValue("token")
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
		idle := h.streamIdleWindow()
		extend := func(dl time.Time) {
			// Best-effort idle-resetting deadline for streaming media range downloads.
			_ = rc.SetWriteDeadline(dl)
		}
		extend(time.Now().Add(idle))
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
		streamReader := &idleDeadlineReader{src: got.Body, idleWindow: idle, extend: extend, lastExtend: time.Now()}
		// Client disconnects mid-stream are expected for range video playback.
		_, _ = io.Copy(w, streamReader)
	}
}

func (h *Handler) AdminPreviewAsset() http.HandlerFunc {
	return h.auth.RequirePermission("admin.media.preview", func(w http.ResponseWriter, r *http.Request, _ access.Principal) {
		if h.objects == nil {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusServiceUnavailable, "mediaedge.unavailable", nil)
			return
		}
		key := strings.TrimSpace(r.URL.Query().Get("assetKey"))
		if !objectstore.ValidObjectKey(key) {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "mediaedge.invalid_request", nil)
			return
		}
		targetKey := key
		variant := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("variant")))
		if variant != "" && variant != "original" && h.metadata != nil {
			if meta, found, err := h.metadata.GetMetadata(r.Context(), key); err == nil && found && meta.Status == "ready" {
				for _, v := range meta.Variants {
					if strings.EqualFold(v.Preset, variant) && objectstore.ValidObjectKey(v.Key) {
						targetKey = v.Key
						break
					}
				}
			}
		}
		rc := http.NewResponseController(w)
		idle := h.streamIdleWindow()
		extend := func(dl time.Time) {
			// Best-effort idle-resetting deadline for streaming admin preview range reads.
			_ = rc.SetWriteDeadline(dl)
		}
		extend(time.Now().Add(idle))
		var startPtr, endPtr *int64
		if rangeHdr := r.Header.Get("Range"); strings.HasPrefix(rangeHdr, "bytes=") {
			if s, e, ok := parseSingleByteRange(strings.TrimPrefix(rangeHdr, "bytes=")); ok {
				startPtr, endPtr = s, e
			}
		}
		got, err := h.objects.GetObject(r.Context(), objectstore.GetInput{Key: targetKey, Start: startPtr, End: endPtr})
		if err != nil && targetKey != key && errors.Is(err, objectstore.ErrNotFound) {
			got, err = h.objects.GetObject(r.Context(), objectstore.GetInput{Key: key, Start: startPtr, End: endPtr})
		}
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
		contentType := got.Info.ContentType
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "private, max-age=300")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Accept-Ranges", "bytes")
		if got.Info.ETag != "" {
			w.Header().Set("ETag", got.Info.ETag)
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
		streamReader := &idleDeadlineReader{src: got.Body, idleWindow: idle, extend: extend, lastExtend: time.Now()}
		// Client disconnects mid-stream are expected for video scrub previews.
		_, _ = io.Copy(w, streamReader)
	})
}

func (h *Handler) GetAssetMetadata() http.HandlerFunc {
	return h.auth.Optional(func(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
		key := r.PathValue("assetKey")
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
		msg := err.Error()
		if strings.Contains(msg, "exceeds configured quota") {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusRequestEntityTooLarge, "mediaedge.file_too_large", nil)
			return
		}
		if strings.Contains(msg, "content type is not allowed") {
			transport.WriteError(h.resp, w, r, locales.Catalog(), http.StatusUnprocessableEntity, "mediaedge.unsupported_media_type", nil)
			return
		}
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
