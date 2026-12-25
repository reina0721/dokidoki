// Package api defines pure domain models, constants, sentinel errors, and the
// persistence contract for illustration, manga, and photography portfolios.
package api

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

const (
	// Work kinds.
	KindIllustration = "illustration"
	KindManga        = "manga"
	KindPhoto        = "photo"

	// Upload asset purposes registered in domains.assets.
	PurposeIllustrationImage = "illustration-image"
	PurposeMangaPage         = "manga-page"
	PurposePhotoOriginal     = "photo-original"

	// Reading directions for manga series and chapters.
	ReadingDirectionWebtoon = "webtoon"
	ReadingDirectionRTL     = "rtl"
	ReadingDirectionLTR     = "ltr"

	// Manga series publication statuses.
	SeriesStatusOngoing   = "ongoing"
	SeriesStatusCompleted = "completed"
	SeriesStatusHiatus    = "hiatus"

	// Sensitivity ratings.
	SensitivityAllAges       = "all_ages"
	SensitivitySensitiveMask = "sensitive_mask"
	SensitivitySpoiler       = "spoiler"

	// AIGC declarations.
	AIGCNone      = "none"
	AIGCAssisted  = "assisted"
	AIGCGenerated = "generated"

	// Work visibility levels.
	VisibilityPublic        = "public"
	VisibilityFollowersOnly = "followers_only"
	VisibilityPrivate       = "private"
	VisibilitySponsorsOnly  = "sponsors_only"
	VisibilityVIPOnly       = "vip_only"
	VisibilityPaid          = "paid"

	// Original image download policies.
	DownloadPolicyInheritProfile = "inherit_profile"
	DownloadPolicyAllow          = "allow"
	DownloadPolicyFollowers      = "followers"
	DownloadPolicySponsors       = "sponsors"
	DownloadPolicyPaid           = "paid"
	DownloadPolicyDeny           = "deny"

	// Moderation lifecycle statuses.
	StatusPublished = "published"
	StatusPending   = "pending"
	StatusRejected  = "rejected"
	StatusArchived  = "archived"

	// Comment policy modes.
	CommentPolicyOpen             = "open"
	CommentPolicyFollowersOnly    = "followers_only"
	CommentPolicyFollowersMinDays = "followers_min_days"
	CommentPolicyPreModeration    = "pre_moderation"
	CommentPolicyClosed           = "closed"

	// Public listing sort modes.
	SortLatest  = "latest"
	SortPopular = "popular"

	// Site-wide AIGC default filter modes in runtimecfg.
	AIGCFilterShowAll       = "show_all"
	AIGCFilterDeprioritize  = "deprioritize"
	AIGCFilterHideGenerated = "hide_generated"
)

var (
	ErrNotFound               = errors.New("visual work not found")
	ErrSeriesNotFound         = errors.New("manga series not found")
	ErrPageNotFound           = errors.New("visual work page not found")
	ErrForbidden              = errors.New("visual work action forbidden")
	ErrInvalidState           = errors.New("invalid visual work state transition")
	ErrDuplicateChapter       = errors.New("duplicate manga chapter number in series")
	ErrAssetOwnershipMismatch = errors.New("asset ownership mismatch")
)

// ValidKind reports whether kind is a supported visual work kind.
func ValidKind(kind string) bool {
	switch kind {
	case KindIllustration, KindManga, KindPhoto:
		return true
	default:
		return false
	}
}

// ValidPurpose reports whether purpose is a supported upload purpose for visual works.
func ValidPurpose(purpose string) bool {
	switch purpose {
	case PurposeIllustrationImage, PurposeMangaPage, PurposePhotoOriginal:
		return true
	default:
		return false
	}
}

// PurposeForKind maps a visual work kind to its canonical asset purpose.
func PurposeForKind(kind string) string {
	switch kind {
	case KindManga:
		return PurposeMangaPage
	case KindPhoto:
		return PurposePhotoOriginal
	default:
		return PurposeIllustrationImage
	}
}

// ValidReadingDirection reports whether dir is a supported manga reading direction.
func ValidReadingDirection(dir string) bool {
	switch dir {
	case ReadingDirectionWebtoon, ReadingDirectionRTL, ReadingDirectionLTR:
		return true
	default:
		return false
	}
}

// ValidSeriesStatus reports whether status is a supported manga series status.
func ValidSeriesStatus(status string) bool {
	switch status {
	case SeriesStatusOngoing, SeriesStatusCompleted, SeriesStatusHiatus:
		return true
	default:
		return false
	}
}

// ValidSensitivityRating reports whether rating is a supported sensitivity rating.
func ValidSensitivityRating(rating string) bool {
	switch rating {
	case SensitivityAllAges, SensitivitySensitiveMask, SensitivitySpoiler:
		return true
	default:
		return false
	}
}

// ValidAIGCDeclaration reports whether decl is a supported AIGC declaration.
func ValidAIGCDeclaration(decl string) bool {
	switch decl {
	case AIGCNone, AIGCAssisted, AIGCGenerated:
		return true
	default:
		return false
	}
}

// ValidVisibility reports whether vis is a supported work visibility mode.
func ValidVisibility(vis string) bool {
	switch vis {
	case VisibilityPublic, VisibilityFollowersOnly, VisibilityPrivate,
		VisibilitySponsorsOnly, VisibilityVIPOnly, VisibilityPaid:
		return true
	default:
		return false
	}
}

// ValidDownloadPolicy reports whether policy is a supported download policy mode.
func ValidDownloadPolicy(policy string) bool {
	switch policy {
	case DownloadPolicyInheritProfile, DownloadPolicyAllow, DownloadPolicyFollowers,
		DownloadPolicySponsors, DownloadPolicyPaid, DownloadPolicyDeny:
		return true
	default:
		return false
	}
}

// ValidCommentPolicyMode reports whether mode is a supported comment policy mode.
func ValidCommentPolicyMode(mode string) bool {
	switch mode {
	case CommentPolicyOpen, CommentPolicyFollowersOnly, CommentPolicyFollowersMinDays,
		CommentPolicyPreModeration, CommentPolicyClosed:
		return true
	default:
		return false
	}
}

// NormalizeColorHex validates a 3-digit or 6-digit hex color (with optional leading '#')
// and returns canonical uppercase "#RRGGBB".
func NormalizeColorHex(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 3 && len(s) != 6 {
		return "", false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return "", false
		}
	}
	s = strings.ToUpper(s)
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	return "#" + s, true
}

// EXIFData holds structured camera and exposure metadata extracted from a photograph or image.
type EXIFData struct {
	CameraMake   string
	CameraModel  string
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

// ImageVariant represents one derived rendition produced by media-worker.
type ImageVariant struct {
	Preset string
	Format string
	Width  int
	Height int
	Key    string
	Bytes  int64
}

// WorkPage is one ordered image page within an illustration portfolio, manga chapter, or photo set.
type WorkPage struct {
	PageID           string
	PageOrder        int
	AssetKey         string
	ScrubbedKey      string
	EXIFScrubbed     bool
	Caption          string
	Width            int
	Height           int
	BlurHash         string
	Variants         []ImageVariant
	EXIF             *EXIFData
	DominantColors   []string
	PrimaryColorHex  string
	ProcessingStatus string
}

// CommercialDisclosure records mandatory commercial promotion metadata on a work.
type CommercialDisclosure struct {
	ContainsCommercialPromotion bool
	DisclosureLabel             string
	BrandDealID                 string
	BrandName                   string
	Locked                      bool
}

// CommentPolicy governs commenting rules for a visual work.
type CommentPolicy struct {
	Mode          string
	MinFollowDays int
}

// IPRegion stores coarse author region metadata captured at publish time.
type IPRegion struct {
	CountryCode string
	RegionName  string
}

// VisualWork is the canonical domain model for an illustration portfolio, manga chapter, or photo set.
type VisualWork struct {
	WorkID               string
	AuthorAccountID      string
	AuthorUID            int64
	Kind                 string
	Title                string
	Description          string
	CoverKey             string
	SeriesID             string
	VolumeNumber         int
	ChapterNumber        float64
	ReadingDirection     string
	Pages                []WorkPage
	PageCount            int
	DominantColors       []string
	PrimaryColorHex      string
	TagIDs               []int64
	Topics               []string
	SensitivityRating    string
	SpoilerReason        string
	AIGCDeclaration      string
	AIGCModelNote        string
	Visibility           string
	RequiredTierID       string
	DownloadPolicy       string
	ScrubOriginalExif    bool
	CommercialDisclosure *CommercialDisclosure
	CommentPolicy        CommentPolicy
	Status               string
	RejectReason         string
	AgeRating            string
	YouthPoolApproved    bool
	IPRegion             *IPRegion
	ViewCount            int64
	LikeCount            int64
	CommentCount         int64
	CreatedAt            int64
	UpdatedAt            int64
}

// MangaSeries groups ordered serialized manga chapters owned by one author.
type MangaSeries struct {
	SeriesID          string
	AuthorAccountID   string
	AuthorUID         int64
	Title             string
	Summary           string
	CoverKey          string
	ReadingDirection  string
	Status            string
	SensitivityRating string
	AIGCDeclaration   string
	TagIDs            []int64
	ChapterCount      int64
	CreatedAt         int64
	UpdatedAt         int64
}

// ChapterRef is a compact directory/navigation entry for one manga chapter.
type ChapterRef struct {
	WorkID            string
	Title             string
	CoverKey          string
	VolumeNumber      int
	ChapterNumber     float64
	PageCount         int
	ReadingDirection  string
	SensitivityRating string
	Visibility        string
	CreatedAt         int64
}

// NavigationResult provides series context and previous/next chapter pointers for a manga chapter.
type NavigationResult struct {
	Series          *MangaSeries
	CurrentChapter  ChapterRef
	PreviousChapter *ChapterRef
	NextChapter     *ChapterRef
	TotalChapters   int64
}

// CreateWorkInput holds validated data for persisting a new visual work.
type CreateWorkInput struct {
	AuthorAccountID      string
	AuthorUID            int64
	Kind                 string
	Title                string
	Description          string
	CoverKey             string
	SeriesID             string
	VolumeNumber         int
	ChapterNumber        float64
	ReadingDirection     string
	Pages                []WorkPage
	TagIDs               []int64
	Topics               []string
	SensitivityRating    string
	SpoilerReason        string
	AIGCDeclaration      string
	AIGCModelNote        string
	Visibility           string
	RequiredTierID       string
	DownloadPolicy       string
	ScrubOriginalExif    bool
	CommercialDisclosure *CommercialDisclosure
	CommentPolicy        CommentPolicy
	Status               string
	AgeRating            string
	YouthPoolApproved    bool
	IPRegion             *IPRegion
	Now                  int64
}

// UpdateWorkInput holds partial updates for an existing visual work.
type UpdateWorkInput struct {
	WorkID                  string
	ActorAccountID          string
	Title                   *string
	Description             *string
	CoverKey                *string
	SeriesID                *string
	VolumeNumber            *int
	ChapterNumber           *float64
	ReadingDirection        *string
	Pages                   *[]WorkPage
	TagIDs                  *[]int64
	Topics                  *[]string
	SensitivityRating       *string
	SpoilerReason           *string
	AIGCDeclaration         *string
	AIGCModelNote           *string
	Visibility              *string
	RequiredTierID          *string
	DownloadPolicy          *string
	ScrubOriginalExif       *bool
	CommercialDisclosure    *CommercialDisclosure
	CommercialDisclosureSet bool
	CommentPolicy           *CommentPolicy
	Now                     int64
}

// PublicListQuery filters public visual works with bounded cursor or offset pagination.
type PublicListQuery struct {
	Kind                   string
	Sensitivity            string
	ExcludeAIGC            bool
	ExcludeGeneratedAIGC   bool
	DeprioritizeGenerated  bool
	AIGCOnly               bool
	ColorHex               string
	TagIDs                 []int64
	AuthorUID              *int64
	SeriesID               string
	Sort                   string // "latest" or "popular"
	YouthOnly              bool
	ExcludedAuthors        []string
	ExcludedTagIDs         []int64
	Page                   int
	PageSize               int
}

// AuthorListQuery filters works belonging to the authenticated author.
type AuthorListQuery struct {
	AuthorAccountID string
	Kind            string
	Status          string
	SeriesID        string
	Page            int
	PageSize        int
}

// AdminListQuery filters works for moderation queues.
type AdminListQuery struct {
	Status      string
	Kind        string
	Sensitivity string
	AuthorUID   *int64
	Query       string
	Page        int
	PageSize    int
}

// ApproveInput approves a pending or rejected visual work.
type ApproveInput struct {
	WorkID            string
	AgeRating         *string
	YouthPoolApproved *bool
	Now               int64
}

// RejectInput rejects a visual work with a moderation reason.
type RejectInput struct {
	WorkID string
	Reason string
	Now    int64
}

// CreateSeriesInput creates a new manga series.
type CreateSeriesInput struct {
	AuthorAccountID   string
	AuthorUID         int64
	Title             string
	Summary           string
	CoverKey          string
	ReadingDirection  string
	Status            string
	SensitivityRating string
	AIGCDeclaration   string
	TagIDs            []int64
	Now               int64
}

// UpdateSeriesInput updates fields on an existing manga series.
type UpdateSeriesInput struct {
	SeriesID          string
	ActorAccountID    string
	Title             *string
	Summary           *string
	CoverKey          *string
	ReadingDirection  *string
	Status            *string
	SensitivityRating *string
	AIGCDeclaration   *string
	TagIDs            *[]int64
	Now               int64
}

// ListSeriesQuery filters manga series listings.
type ListSeriesQuery struct {
	AuthorUID       *int64
	Status          string
	Sensitivity     string
	ExcludeAIGC     bool
	AIGCOnly        bool
	TagIDs          []int64
	YouthOnly       bool
	ExcludedAuthors []string
	ExcludedTagIDs  []int64
	Page            int
	PageSize        int
}

// SpaceListQuery lists visual works for a creator's personal space tab.
type SpaceListQuery struct {
	AuthorAccountID    string
	IncludeFollowers   bool
	IncludeAllVisibles bool
	Query              string
	Sort               string
	MinCreatedAt       int64
	YouthOnly          bool
	Limit              int
	CursorTime         int64
	CursorID           string
}

// ExportBundle contains all personal visual works and manga series for data export.
type ExportBundle struct {
	Works  []VisualWork
	Series []MangaSeries
}

// Store is the persistence contract owned by domains.visualworks.
type Store interface {
	// Visual work CRUD & metadata sync
	CreateWork(ctx context.Context, in CreateWorkInput) (VisualWork, error)
	GetWork(ctx context.Context, workID string) (VisualWork, error)
	BatchGetWorks(ctx context.Context, workIDs []string) (map[string]VisualWork, error)
	UpdateWork(ctx context.Context, in UpdateWorkInput) (VisualWork, error)
	DeleteWork(ctx context.Context, workID, actorAccountID string, isAdmin bool, now int64) error
	SyncPagesMetadata(ctx context.Context, workID string, pages []WorkPage, dominantColors []string, primaryColorHex string, now int64) error

	// Listings & moderation
	ListPublicWorks(ctx context.Context, q PublicListQuery) ([]VisualWork, int64, error)
	ListAuthorWorks(ctx context.Context, q AuthorListQuery) ([]VisualWork, int64, error)
	ListAdminWorks(ctx context.Context, q AdminListQuery) ([]VisualWork, int64, error)
	ApproveWork(ctx context.Context, in ApproveInput) (VisualWork, error)
	RejectWork(ctx context.Context, in RejectInput) (VisualWork, error)
	ModerationRemoveWork(ctx context.Context, workID, reason string, now int64) error
	ModerationRestoreWork(ctx context.Context, workID string, now int64) error

	// Manga series & chapter directory/navigation
	CreateSeries(ctx context.Context, in CreateSeriesInput) (MangaSeries, error)
	GetSeries(ctx context.Context, seriesID string) (MangaSeries, error)
	ListSeries(ctx context.Context, q ListSeriesQuery) ([]MangaSeries, int64, error)
	UpdateSeries(ctx context.Context, in UpdateSeriesInput) (MangaSeries, error)
	DeleteSeries(ctx context.Context, seriesID, actorAccountID string, now int64) error
	ListSeriesChapters(ctx context.Context, seriesID string, includeUnpublished bool, youthOnly bool) ([]ChapterRef, error)
	GetChapterNavigation(ctx context.Context, workID string, youthOnly bool) (NavigationResult, error)

	// Cross-domain passive contribution queries
	ListSpaceWorks(ctx context.Context, q SpaceListQuery) ([]VisualWork, bool, error)
	CountSpaceWorks(ctx context.Context, q SpaceListQuery) (int64, error)
	ListFeedWorks(ctx context.Context, q content.FeedQuery) ([]VisualWork, bool, error)
	SearchLocalWorks(ctx context.Context, q content.SearchFallbackQuery) ([]VisualWork, error)
	ListWorksByTagIDs(ctx context.Context, q content.TagContentQuery) ([]VisualWork, bool, error)
	CountWorksByTagIDs(ctx context.Context, tagIDs []int64) (int64, error)
	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}

// ImageVariantRecord structurally matches assets.metadata@1.0.0 variant records.
type ImageVariantRecord = struct {
	Preset string
	Format string
	Width  int
	Height int
	Key    string
	Bytes  int64
}

// AssetEXIF structurally matches assets.metadata@1.0.0 EXIF records.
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

// AssetExtendedMetadata structurally matches assets.metadata@1.0.0 extended records.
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

// AssetMetadataReader structurally matches assets.metadata@1.0.0.
type AssetMetadataReader interface {
	GetExtendedMetadata(ctx context.Context, assetKey string) (AssetExtendedMetadata, bool, error)
	BatchExtendedMetadata(ctx context.Context, assetKeys []string) (map[string]AssetExtendedMetadata, error)
}
