package api

import (
	"context"
	"errors"
	"time"
)

var (
	ErrQuotaExceeded        = errors.New("upload file size exceeds configured quota")
	ErrUnsupportedMediaType = errors.New("upload content type is not allowed for purpose")
)

type DirectUploadGrant = struct {
	AssetKey  string
	UploadURL string
	Method    string
	Headers   map[string]string
	ExpiresAt int64
}

type PurposeSigner interface {
	SignDirectUpload(ctx context.Context, owner, purpose, contentType string, maxBytes int64) (DirectUploadGrant, error)
}

type ImageVariantRecord = struct {
	Preset string
	Format string
	Width  int
	Height int
	Key    string
	Bytes  int64
}

type AssetEXIF = struct {
	Make         string
	Model        string
	LensModel    string
	FocalLength  string
	Aperture     string
	ExposureTime string
	ISO          int
	TakenAt      int64
	Orientation  int
	ColorSpace   string
	HasGPS       bool
	GPSScrubbed  bool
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

type AssetExtendedMetadata = struct {
	AssetKey       string
	Owner          string
	Purpose        string
	Width          int
	Height         int
	BlurHash       string
	Status         string
	Variants       []ImageVariantRecord
	UpdatedAt      int64
	EXIF           *AssetEXIF
	DominantColors []string
	EXIFScrubbed   bool
	ScrubbedKey    string
}

type MetadataStore interface {
	UpsertMetadata(ctx context.Context, meta AssetMetadata) error
	GetMetadata(ctx context.Context, assetKey string) (AssetMetadata, bool, error)
	BatchMetadata(ctx context.Context, assetKeys []string) (map[string]AssetMetadata, error)
	UpsertExtendedMetadata(ctx context.Context, meta AssetExtendedMetadata) error
	GetExtendedMetadata(ctx context.Context, assetKey string) (AssetExtendedMetadata, bool, error)
	BatchExtendedMetadata(ctx context.Context, assetKeys []string) (map[string]AssetExtendedMetadata, error)
}

type ImageProcessEnqueueInput = struct {
	AssetKey          string
	Owner             string
	Purpose           string
	ExtractEXIF       bool
	StripGPS          bool
	ExtractPalette    bool
	PaletteMaxColors  int
	ScrubOriginalEXIF bool
	WatermarkEnabled  bool
	WatermarkText     string
	WatermarkOpacity  float64
}

type ImageProcessorEnqueuer interface {
	EnqueueImageProcess(ctx context.Context, in ImageProcessEnqueueInput) (string, error)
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

type MultipartManager interface {
	InitMultipart(ctx context.Context, owner, purpose, contentType string, declaredBytes int64) (MultipartSession, error)
	PresignPart(ctx context.Context, owner, uploadID string, partNumber int32) (PartGrant, error)
	PresignPartsBatch(ctx context.Context, owner, uploadID string, partNumbers []int32) ([]PartGrant, error)
	CompleteMultipart(ctx context.Context, owner, uploadID string, parts []CompletedPartInput) (CompletedUpload, error)
	AbortMultipart(ctx context.Context, owner, uploadID string) error
}

type MultipartSessionRecord struct {
	UploadID         string
	ProviderUploadID string
	ObjectKey        string
	Owner            string
	Purpose          string
	ContentType      string
	DeclaredBytes    int64
	Status           string
	CreatedAt        time.Time
	ExpiresAt        time.Time
}

type MultipartStore interface {
	Journal
	CreateMultipartSession(ctx context.Context, rec MultipartSessionRecord) error
	FindMultipartSession(ctx context.Context, uploadID string) (MultipartSessionRecord, bool, error)
	MarkMultipartStatus(ctx context.Context, uploadID, expectedStatus, newStatus string) (bool, error)
}
