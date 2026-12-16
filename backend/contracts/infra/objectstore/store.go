// Package objectstore defines a vendor-neutral pluggable object storage and multipart direct-upload contract.
package objectstore

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"
)

var (
	ErrNotFound          = errors.New("object not found")
	ErrInvalidKey        = errors.New("invalid object key")
	ErrUnavailable       = errors.New("object storage unavailable")
	ErrOwnershipMismatch = errors.New("object ownership mismatch")
)

// Upload transport routing modes across direct presigned PUT, same-origin server streaming relay,
// and smart auto-fallback (direct-first with seamless CORS / mixed-content / private-host relay fallback).
const (
	TransportInherit = ""
	TransportAuto    = "auto"
	TransportProxy   = "proxy"
	TransportDirect  = "direct"
)

// NormalizeTransportMode normalizes raw transport mode strings onto "auto", "proxy", or "direct".
func NormalizeTransportMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case TransportProxy, "relay", "server":
		return TransportProxy
	case TransportDirect, "presigned":
		return TransportDirect
	default:
		return TransportAuto
	}
}

// ValidObjectKey rejects traversal segments, leading slashes, backslashes, query/fragment delimiters, and control bytes.
func ValidObjectKey(key string) bool {
	if key == "" || len(key) > 512 || strings.HasPrefix(key, "/") || strings.HasSuffix(key, "/") {
		return false
	}
	if strings.ContainsAny(key, "\\?#\x00\r\n") {
		return false
	}
	for _, seg := range strings.Split(key, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

type PutInput struct {
	Key          string
	Body         io.Reader
	Size         int64
	ContentType  string
	CacheControl string
	Metadata     map[string]string
}

type ObjectInfo struct {
	Key          string
	Size         int64
	ETag         string
	ContentType  string
	LastModified time.Time
}

type GetInput struct {
	Key   string
	Start *int64
	End   *int64
}

type GetOutput struct {
	Body          io.ReadCloser
	Info          ObjectInfo
	ContentLength int64
	ContentRange  string
}

type PresignInput struct {
	Key                string
	Expires            time.Duration
	ContentType        string
	ContentDisposition string
	MaxBytes           int64
}

type PresignGrant struct {
	URL           string
	RelayURL      string
	TransportMode string
	Method        string
	Headers       map[string]string
	ExpiresAt     time.Time
}

type MultipartInit struct {
	UploadID string
	Key      string
}

type CompletedPart struct {
	PartNumber int32
	ETag       string
}

type ListOutput struct {
	Objects               []ObjectInfo
	NextContinuationToken string
	Truncated             bool
}

type Store interface {
	DriverName() string
	PutObject(ctx context.Context, in PutInput) (ObjectInfo, error)
	GetObject(ctx context.Context, in GetInput) (GetOutput, error)
	HeadObject(ctx context.Context, key string) (ObjectInfo, error)
	DeleteObject(ctx context.Context, key string) error
	ListPrefix(ctx context.Context, prefix string, maxKeys int, continuationToken string) (ListOutput, error)
	PresignPut(ctx context.Context, in PresignInput) (PresignGrant, error)
	PresignGet(ctx context.Context, in PresignInput) (PresignGrant, error)
	InitMultipart(ctx context.Context, key, contentType string) (MultipartInit, error)
	PresignUploadPart(ctx context.Context, key, uploadID string, partNumber int32, expires time.Duration) (PresignGrant, error)
	CompleteMultipart(ctx context.Context, key, uploadID string, parts []CompletedPart) (ObjectInfo, error)
	AbortMultipart(ctx context.Context, key, uploadID string) error
}

// BatchPartPresigner is an optional fast-path capability allowing clients to sign
// up to N multipart chunk URLs in a single control-plane round-trip.
type BatchPartPresigner interface {
	PresignUploadPartsBatch(ctx context.Context, key, uploadID string, partNumbers []int32, expires time.Duration) (map[int32]PresignGrant, error)
}

// PresignPartsBatch signs multiple part numbers in one batch, using BatchPartPresigner when supported.
func PresignPartsBatch(ctx context.Context, st Store, key, uploadID string, partNumbers []int32, expires time.Duration) (map[int32]PresignGrant, error) {
	if st == nil {
		return nil, ErrUnavailable
	}
	if b, ok := st.(BatchPartPresigner); ok {
		return b.PresignUploadPartsBatch(ctx, key, uploadID, partNumbers, expires)
	}
	out := make(map[int32]PresignGrant, len(partNumbers))
	for _, pn := range partNumbers {
		g, err := st.PresignUploadPart(ctx, key, uploadID, pn, expires)
		if err != nil {
			return nil, err
		}
		out[pn] = g
	}
	return out, nil
}

// ProviderEntry wraps an objectstore.Store contributed passively by an integration leaf
// to slot "storage.object-stores@1" so Quadrant-0 system extensions (backup & cold audit archiving)
// consume object storage without upward quadrant dependency edges.
type ProviderEntry struct {
	ID    string
	Store Store
}

// ProviderSink collects passive object store contributions during assembly.
type ProviderSink interface {
	AddObjectStore(ProviderEntry) error
}

// MultipartUploader is an optional server-side streaming part-upload capability implemented by
// both local and remote object stores to power zero-buffer same-origin relay ("proxy" / "auto" fallback).
type MultipartUploader interface {
	UploadPartStream(ctx context.Context, key, uploadID string, partNumber int32, body io.Reader, size int64) (etag string, err error)
}

// UploadedPart describes a single persisted chunk of an open multipart upload session.
type UploadedPart struct {
	PartNumber int32
	ETag       string
	Size       int64
}

// MultipartPartLister is an optional capability reporting already-persisted parts of an open
// multipart upload so interrupted web, desktop, and mobile clients can resume from the last chunk.
type MultipartPartLister interface {
	ListMultipartParts(ctx context.Context, key, uploadID string) ([]UploadedPart, error)
}

// TransportInspector is an optional capability reporting the store's configured upload transport mode
// and endpoint URL so HTTP edges can proactively switch to same-origin relay when HTTPS->HTTP mixed
// content or non-public internal endpoints would block browser direct uploads.
type TransportInspector interface {
	ConfiguredTransportMode() string
	RawEndpointURL() string
}
