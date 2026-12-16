package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/locales"
)

var (
	ErrQuotaExceeded        = errors.New("upload file size exceeds configured quota")
	ErrDailyQuotaExceeded   = fmt.Errorf("daily upload byte budget exceeds configured quota: %w", ErrQuotaExceeded)
	ErrUnsupportedMediaType = errors.New("upload content type is not allowed for purpose")
)

// QuotaError carries a localized user-facing quota diagnostic while unwrapping to
// ErrQuotaExceeded / ErrDailyQuotaExceeded and satisfying fault.Classify rejection.
type QuotaError struct {
	Code      string
	Locale    string
	Localized string
	Cause     error
}

func (e *QuotaError) Error() string {
	if e == nil {
		return ""
	}
	if e.Localized != "" && e.Cause != nil {
		return e.Localized + " (" + e.Cause.Error() + ")"
	}
	if e.Localized != "" {
		return e.Localized
	}
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return e.Code
}

func (e *QuotaError) Unwrap() error          { return e.Cause }
func (e *QuotaError) BusinessRejected() bool { return true }
func (e *QuotaError) QuotaExceeded() bool    { return true }
func (e *QuotaError) DailyQuotaExceeded() bool {
	return e != nil && e.Code == "assets.daily_quota_exceeded"
}
func (e *QuotaError) LocalizedMessage() string {
	if e == nil {
		return ""
	}
	return e.Localized
}

// NewFileQuotaError constructs a localized per-file upload quota error for ctx.
func NewFileQuotaError(ctx context.Context) error {
	loc, msg := locales.Catalog().Render(expression.AcceptedLocales(ctx), "assets.file_quota_exceeded", nil)
	return &QuotaError{
		Code:      "assets.file_quota_exceeded",
		Locale:    loc,
		Localized: msg,
		Cause:     ErrQuotaExceeded,
	}
}

// NewDailyQuotaError constructs a localized per-account daily upload byte budget error for ctx.
func NewDailyQuotaError(ctx context.Context) error {
	loc, msg := locales.Catalog().Render(expression.AcceptedLocales(ctx), "assets.daily_quota_exceeded", nil)
	return &QuotaError{
		Code:      "assets.daily_quota_exceeded",
		Locale:    loc,
		Localized: msg,
		Cause:     ErrDailyQuotaExceeded,
	}
}

// AccountSummary is the narrow cross-leaf identity projection from accounts.directory@1.
type AccountSummary = domain.AccountSummary

// AccountDirectory resolves account roles and canonical identity aliases for upload tier classification.
type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
}

// TierResolver classifies an upload caller's effective quota tier (admin, vip, creator, or member)
// and canonical account/UID aliases without defaulting unprivileged users to TierAdmin.
type TierResolver struct {
	Accounts     AccountDirectory
	Entitlements entitlement.Evaluator
}

// ResolveIdentity resolves the caller's effective upload quota tier and all known owner ID aliases
// (both immutable AccountID UUID and numeric public UID when available) for daily quota accounting.
func (r TierResolver) ResolveIdentity(ctx context.Context, owner string) (string, []string) {
	owner = strings.TrimSpace(owner)
	if owner == "" {
		return quota.TierMember, nil
	}
	aliases := []string{owner}
	addAlias := func(v string) {
		v = strings.TrimSpace(v)
		if v != "" && !slices.Contains(aliases, v) {
			aliases = append(aliases, v)
		}
	}
	var roles []string
	accountUUID := owner
	if r.Accounts != nil {
		if acc, found, err := r.Accounts.ByAccountID(ctx, owner); err == nil && found {
			roles = append(roles, acc.Roles...)
			if acc.AccountID != "" {
				accountUUID = acc.AccountID
				addAlias(acc.AccountID)
			}
			if acc.UID > 0 {
				addAlias(strconv.FormatInt(acc.UID, 10))
			}
		} else if uid, pErr := strconv.ParseInt(owner, 10, 64); pErr == nil && uid > 0 {
			if acc, found, uErr := r.Accounts.ByUID(ctx, uid); uErr == nil && found {
				roles = append(roles, acc.Roles...)
				if acc.AccountID != "" {
					accountUUID = acc.AccountID
					addAlias(acc.AccountID)
				}
				if acc.UID > 0 {
					addAlias(strconv.FormatInt(acc.UID, 10))
				}
			}
		}
	}
	if r.Entitlements != nil && accountUUID != "" {
		if pol, err := r.Entitlements.GetPlaybackPolicy(ctx, accountUUID, "", ""); err == nil && pol.IsVIP {
			roles = append(roles, quota.TierVIP)
		}
	}
	return quota.ClassifyTier(roles), aliases
}

// ResolveOwnerTier returns the caller's effective upload quota tier (defaulting to TierMember).
func (r TierResolver) ResolveOwnerTier(ctx context.Context, owner string) string {
	tier, _ := r.ResolveIdentity(ctx, owner)
	return tier
}

// DailyQuotaJournal is implemented by persistent asset stores to atomically enforce
// per-account per-UTC-day byte budgets and look up or abort reservations.
type DailyQuotaJournal interface {
	ReserveWithinDailyQuota(ctx context.Context, r Reservation, owners []string, dailyQuotaBytes int64) error
	AbortReservation(ctx context.Context, id string) error
	LookupReservation(ctx context.Context, id string) (Reservation, bool, error)
}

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
