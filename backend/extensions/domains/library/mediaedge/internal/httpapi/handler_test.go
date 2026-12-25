package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type stubGuard struct{}

func (stubGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, nil) }
}
func (stubGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		next(w, r, access.Principal{AccountID: "acc-1", UID: 10})
	}
}
func (stubGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		next(w, r, access.Principal{AccountID: "acc-admin", UID: 1})
	}
}

type stubResponder struct{}

func (stubResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}
func (stubResponder) OK(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data}) // Test responder ignores client write error.
}
func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data}) // Test responder ignores client write error.
}
func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(map[string]any{"code": spec.Code}) // Test responder ignores client write error.
}

type stubMultipart struct{}

func (stubMultipart) InitMultipart(_ context.Context, _, purpose, _ string, _ int64) (MultipartSession, error) {
	return MultipartSession{UploadID: "up-1", AssetKey: "k-1", Purpose: purpose, ExpiresAt: time.Now().Add(time.Hour).UnixMilli()}, nil
}
func (stubMultipart) GetMultipartStatus(_ context.Context, owner, uploadID string) (MultipartUploadStatus, error) {
	if uploadID == "up-forbidden" || owner != "acc-1" {
		return MultipartUploadStatus{}, objectstore.ErrOwnershipMismatch
	}
	if uploadID != "up-1" {
		return MultipartUploadStatus{}, objectstore.ErrNotFound
	}
	return MultipartUploadStatus{
		UploadID:      uploadID,
		AssetKey:      "k-1",
		Purpose:       "video-stream",
		ContentType:   "video/mp4",
		DeclaredBytes: 16777216,
		Status:        "open",
		Parts: []UploadedPartInfo{
			{PartNumber: 1, ETag: "etag-p1", Size: 8388608},
		},
		ExpiresAt: time.Now().Add(time.Hour).UnixMilli(),
	}, nil
}
func (stubMultipart) PresignPart(_ context.Context, _, _ string, partNumber int32) (PartGrant, error) {
	return PartGrant{PartNumber: partNumber, UploadURL: "https://example.test/part", Method: http.MethodPut, ExpiresAt: time.Now().Add(time.Hour).UnixMilli()}, nil
}
func (stubMultipart) PresignPartsBatch(_ context.Context, _, _ string, partNumbers []int32) ([]PartGrant, error) {
	out := make([]PartGrant, 0, len(partNumbers))
	for _, pn := range partNumbers {
		out = append(out, PartGrant{PartNumber: pn, UploadURL: "https://example.test/part", Method: http.MethodPut, ExpiresAt: time.Now().Add(time.Hour).UnixMilli()})
	}
	return out, nil
}
func (stubMultipart) CompleteMultipart(_ context.Context, _, uploadID string, _ []CompletedPartInput) (CompletedUpload, error) {
	return CompletedUpload{UploadID: uploadID, AssetKey: "k-1", ETag: `"abc"`, Size: 10}, nil
}
func (stubMultipart) AbortMultipart(_ context.Context, _, _ string) error { return nil }

type stubMeta struct{}

func (stubMeta) GetMetadata(_ context.Context, key string) (AssetMetadata, bool, error) {
	if key != "k-1" {
		return AssetMetadata{}, false, nil
	}
	return AssetMetadata{AssetKey: "k-1", Purpose: "moment-image", Width: 640, Height: 480, BlurHash: "L00000", Status: "ready", UpdatedAt: time.Now().UnixMilli()}, true, nil
}

type stubTokens struct{}

func (stubTokens) VerifyAndWriteUpload(_ context.Context, token string, r io.Reader, _ int64) (string, int64, error) {
	if token != "good-up" {
		return "", 0, objectstore.ErrInvalidKey
	}
	b, _ := io.ReadAll(r)
	return `"etag123"`, int64(len(b)), nil
}
func (stubTokens) VerifyDownload(token string) (string, string, string, error) {
	if token != "good-dl" {
		return "", "", "", objectstore.ErrInvalidKey
	}
	return "k-1", "text/plain", "", nil
}

type stubObjects struct{ objectstore.Store }

func (stubObjects) GetObject(_ context.Context, in objectstore.GetInput) (objectstore.GetOutput, error) {
	data := []byte("0123456789")
	if in.Start != nil && in.End != nil {
		sub := data[*in.Start : *in.End+1]
		return objectstore.GetOutput{
			Body:          io.NopCloser(bytes.NewReader(sub)),
			Info:          objectstore.ObjectInfo{Key: in.Key, Size: int64(len(data)), ETag: `"etag123"`, ContentType: "text/plain"},
			ContentLength: int64(len(sub)),
			ContentRange:  "bytes 0-3/10",
		}, nil
	}
	return objectstore.GetOutput{
		Body:          io.NopCloser(bytes.NewReader(data)),
		Info:          objectstore.ObjectInfo{Key: in.Key, Size: int64(len(data)), ETag: `"etag123"`, ContentType: "text/plain"},
		ContentLength: int64(len(data)),
	}, nil
}

func TestMediaEdgeEndpoints(t *testing.T) {
	h := NewHandler(stubGuard{}, stubResponder{}, stubMultipart{}, stubMeta{}, stubObjects{}, stubTokens{}, nil)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/media/upload-policy", h.GetUploadPolicy())
	mux.HandleFunc("POST /api/v1/media/multipart-uploads", h.InitMultipart())
	mux.HandleFunc("GET /api/v1/media/multipart-uploads/{uploadId}", h.GetMultipartStatus())
	mux.HandleFunc("POST /api/v1/media/multipart-uploads/{uploadId}/parts", h.PresignPart())
	mux.HandleFunc("POST /api/v1/media/multipart-uploads/{uploadId}/parts/batch", h.PresignPartsBatch())
	mux.HandleFunc("POST /api/v1/media/multipart-uploads/{uploadId}/complete", h.CompleteMultipart())
	mux.HandleFunc("DELETE /api/v1/media/multipart-uploads/{uploadId}", h.AbortMultipart())
	mux.HandleFunc("PUT /api/v1/media/direct/{token}", h.DirectUpload())
	mux.HandleFunc("GET /api/v1/media/objects/{token}", h.DownloadObject())
	mux.HandleFunc("GET /api/v1/media/assets/{assetKey}", h.GetAssetMetadata())
	mux.HandleFunc("GET /api/v1/admin/media/preview", h.AdminPreviewAsset())
	r := mux

	req := httptest.NewRequest(http.MethodPost, "/api/v1/media/multipart-uploads", strings.NewReader(`{"purpose":"video-stream","contentType":"video/mp4","fileSizeBytes":1024}`))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("init status=%d body=%s", rec.Code, rec.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodPut, "/api/v1/media/direct/good-up", strings.NewReader("hello"))
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || rec2.Header().Get("ETag") != `"etag123"` {
		t.Fatalf("direct upload status=%d etag=%q", rec2.Code, rec2.Header().Get("ETag"))
	}

	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/media/objects/good-dl", nil)
	req3.Header.Set("Range", "bytes=0-3")
	rec3 := httptest.NewRecorder()
	r.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusPartialContent || rec3.Body.String() != "0123" || rec3.Header().Get("Content-Range") != "bytes 0-3/10" {
		t.Fatalf("range download status=%d body=%q range=%q", rec3.Code, rec3.Body.String(), rec3.Header().Get("Content-Range"))
	}

	req4 := httptest.NewRequest(http.MethodGet, "/api/v1/media/assets/k-1", nil)
	rec4 := httptest.NewRecorder()
	r.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusOK || !strings.Contains(rec4.Body.String(), `"blurhash":"L00000"`) {
		t.Fatalf("metadata status=%d body=%s", rec4.Code, rec4.Body.String())
	}

	// Verify upload-policy endpoint resolves member tier and purposes.
	reqPol := httptest.NewRequest(http.MethodGet, "/api/v1/media/upload-policy", nil)
	recPol := httptest.NewRecorder()
	r.ServeHTTP(recPol, reqPol)
	if recPol.Code != http.StatusOK || !strings.Contains(recPol.Body.String(), `"tier":"member"`) || !strings.Contains(recPol.Body.String(), `"video-stream"`) {
		t.Fatalf("upload-policy status=%d body=%s", recPol.Code, recPol.Body.String())
	}

	// Verify batch part presigning issues multiple part grants in one round-trip.
	reqBatch := httptest.NewRequest(http.MethodPost, "/api/v1/media/multipart-uploads/up-1/parts/batch", strings.NewReader(`{"partNumbers":[1,2,3]}`))
	recBatch := httptest.NewRecorder()
	r.ServeHTTP(recBatch, reqBatch)
	if recBatch.Code != http.StatusCreated || !strings.Contains(recBatch.Body.String(), `"partNumber":3`) {
		t.Fatalf("batch presign status=%d body=%s", recBatch.Code, recBatch.Body.String())
	}

	// Verify member tier file size cap rejects oversized avatar upload with 413.
	reqTooLarge := httptest.NewRequest(http.MethodPost, "/api/v1/media/multipart-uploads", strings.NewReader(`{"purpose":"avatar","contentType":"image/png","fileSizeBytes":999999999}`))
	recTooLarge := httptest.NewRecorder()
	r.ServeHTTP(recTooLarge, reqTooLarge)
	if recTooLarge.Code != http.StatusRequestEntityTooLarge || !strings.Contains(recTooLarge.Body.String(), "mediaedge.file_too_large") {
		t.Fatalf("expected 413 file_too_large, got status=%d body=%s", recTooLarge.Code, recTooLarge.Body.String())
	}

	// Verify MIME whitelist rejects executable contentType for avatar purpose with 422.
	reqBadMime := httptest.NewRequest(http.MethodPost, "/api/v1/media/multipart-uploads", strings.NewReader(`{"purpose":"avatar","contentType":"application/x-msdownload","fileSizeBytes":1024}`))
	recBadMime := httptest.NewRecorder()
	r.ServeHTTP(recBadMime, reqBadMime)
	if recBadMime.Code != http.StatusUnprocessableEntity || !strings.Contains(recBadMime.Body.String(), "mediaedge.unsupported_media_type") {
		t.Fatalf("expected 422 unsupported_media_type, got status=%d body=%s", recBadMime.Code, recBadMime.Body.String())
	}

	// Verify multipart resume inspection returns persisted parts for owner and 403 on ownership mismatch.
	reqStatus := httptest.NewRequest(http.MethodGet, "/api/v1/media/multipart-uploads/up-1", nil)
	recStatus := httptest.NewRecorder()
	r.ServeHTTP(recStatus, reqStatus)
	if recStatus.Code != http.StatusOK || !strings.Contains(recStatus.Body.String(), `"etag":"etag-p1"`) || !strings.Contains(recStatus.Body.String(), `"sizeBytes":8388608`) {
		t.Fatalf("multipart status=%d body=%s", recStatus.Code, recStatus.Body.String())
	}

	reqForbidden := httptest.NewRequest(http.MethodGet, "/api/v1/media/multipart-uploads/up-forbidden", nil)
	recForbidden := httptest.NewRecorder()
	r.ServeHTTP(recForbidden, reqForbidden)
	if recForbidden.Code != http.StatusForbidden || !strings.Contains(recForbidden.Body.String(), "mediaedge.forbidden") {
		t.Fatalf("expected 403 forbidden on cross-account multipart status, got status=%d body=%s", recForbidden.Code, recForbidden.Body.String())
	}

	// Verify admin preview streams stored objects with Range support and rejects traversal keys.
	reqPreview := httptest.NewRequest(http.MethodGet, "/api/v1/admin/media/preview?assetKey=k-1&variant=original", nil)
	reqPreview.Header.Set("Range", "bytes=0-3")
	recPreview := httptest.NewRecorder()
	r.ServeHTTP(recPreview, reqPreview)
	if recPreview.Code != http.StatusPartialContent || recPreview.Body.String() != "0123" || recPreview.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("admin preview range status=%d body=%q nosniff=%q", recPreview.Code, recPreview.Body.String(), recPreview.Header().Get("X-Content-Type-Options"))
	}

	reqBadKey := httptest.NewRequest(http.MethodGet, "/api/v1/admin/media/preview?assetKey=../secret", nil)
	recBadKey := httptest.NewRecorder()
	r.ServeHTTP(recBadKey, reqBadKey)
	if recBadKey.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on invalid assetKey, got status=%d body=%s", recBadKey.Code, recBadKey.Body.String())
	}
}
