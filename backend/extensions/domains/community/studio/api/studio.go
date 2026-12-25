// Package api defines pure domain models, narrow read/write ports, and
// persistence contracts owned by domains.studio.
package api

import (
	"context"
	"errors"
	"strings"
)

const (
	DraftKindVideo   = "video"
	DraftKindMoment  = "moment"
	DraftKindArticle = "article"
	DraftKindPost    = "post"
	DraftKindPodcast = "podcast"

	DraftStatusDraft     = "draft"
	DraftStatusScheduled = "scheduled"
	DraftStatusPublished = "published"

	ScheduleStatusPending   = "pending"
	ScheduleStatusRunning   = "running"
	ScheduleStatusPublished = "published"
	ScheduleStatusCanceled  = "canceled"
	ScheduleStatusFailed    = "failed"

	ReplacementStatusPending  = "pending"
	ReplacementStatusApproved = "approved"
	ReplacementStatusRejected = "rejected"

	ExperimentStatusRunning   = "running"
	ExperimentStatusConcluded = "concluded"
	ExperimentStatusDeleted   = "deleted"

	VariantA   = "A"
	VariantB   = "B"
	VariantTie = "tie"

	WatermarkPosTopLeft     = "top_left"
	WatermarkPosTopRight    = "top_right"
	WatermarkPosBottomLeft  = "bottom_left"
	WatermarkPosBottomRight = "bottom_right"

	InteractionKindAll     = "all"
	InteractionKindComment = "comment"
	InteractionKindDanmaku = "danmaku"

	InteractionActionMarkRead = "mark_read"
	InteractionActionDelete   = "delete"
	InteractionActionPin      = "pin"
	InteractionActionApprove  = "approve"

	Range7d  = "7d"
	Range30d = "30d"
	Range90d = "90d"

	ExportFormatCSV = "csv"
	ExportFormatPDF = "pdf"

	ExportStatusPending   = "pending"
	ExportStatusRunning   = "running"
	ExportStatusCompleted = "completed"
	ExportStatusFailed    = "failed"

	CopyrightOriginal   = "original"
	CopyrightRepost     = "repost"
	CopyrightDerivative = "derivative"

	CCAllRightsReserved = "all_rights_reserved"
	CCBY40              = "CC-BY-4.0"
	CCBYNC40            = "CC-BY-NC-4.0"
	CCBYSA40            = "CC-BY-SA-4.0"
	CC010               = "CC0-1.0"

	AlertStatusOpen         = "open"
	AlertStatusAcknowledged = "acknowledged"
	AlertStatusDismissed    = "dismissed"

	DMCAStatusOpen          = "open"
	DMCAStatusUpheld        = "upheld"
	DMCAStatusRejected      = "rejected"
	DMCAStatusCounterNotice = "counter_noticed"
	DMCAStatusRestored      = "restored"
	DMCAStatusUpheldFinal   = "upheld_final"

	JobKindPublishDue   = "studio.publish-due"
	JobIDPublishSweep   = "studio.publish-sweep"
	JobKindExportReport = "studio.export-report"
)

var (
	ErrNotFound          = errors.New("studio entity not found")
	ErrForbidden         = errors.New("studio operation forbidden")
	ErrInvalidInput      = errors.New("invalid studio input")
	ErrInvalidState      = errors.New("invalid studio state transition")
	ErrLimitExceeded     = errors.New("studio limit exceeded")
	ErrConflict          = errors.New("studio conflict")
	ErrStorageUnavailable = errors.New("studio storage unavailable")
)

// NormalizeDraftKind validates and normalizes supported cross-genre draft kinds.
func NormalizeDraftKind(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case DraftKindVideo:
		return DraftKindVideo, true
	case DraftKindMoment:
		return DraftKindMoment, true
	case DraftKindArticle:
		return DraftKindArticle, true
	case DraftKindPost:
		return DraftKindPost, true
	case DraftKindPodcast:
		return DraftKindPodcast, true
	default:
		return "", false
	}
}

// NormalizeRange validates analytics window parameters ("7d"|"30d"|"90d") and returns day count.
func NormalizeRange(raw, defaultRange string) (string, int, bool) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		v = defaultRange
	}
	switch v {
	case Range7d:
		return Range7d, 7, true
	case Range30d:
		return Range30d, 30, true
	case Range90d:
		return Range90d, 90, true
	default:
		return "", 0, false
	}
}

// NormalizeWatermarkPosition validates allowed watermark overlay corner anchors.
func NormalizeWatermarkPosition(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", WatermarkPosBottomRight:
		return WatermarkPosBottomRight, true
	case WatermarkPosTopLeft:
		return WatermarkPosTopLeft, true
	case WatermarkPosTopRight:
		return WatermarkPosTopRight, true
	case WatermarkPosBottomLeft:
		return WatermarkPosBottomLeft, true
	default:
		return "", false
	}
}

// NormalizeCopyrightDeclaration validates originality declaration values.
func NormalizeCopyrightDeclaration(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case CopyrightOriginal:
		return CopyrightOriginal, true
	case CopyrightRepost:
		return CopyrightRepost, true
	case CopyrightDerivative:
		return CopyrightDerivative, true
	default:
		return "", false
	}
}

// NormalizeCCLicense validates Creative Commons / rights license identifiers.
func NormalizeCCLicense(raw string) (string, bool) {
	switch strings.TrimSpace(raw) {
	case "", CCAllRightsReserved:
		return CCAllRightsReserved, true
	case CCBY40:
		return CCBY40, true
	case CCBYNC40:
		return CCBYNC40, true
	case CCBYSA40:
		return CCBYSA40, true
	case CC010:
		return CC010, true
	default:
		return "", false
	}
}

// PartSource structurally matches videos.studio@1 StudioPartSource without cross-leaf imports.
type PartSource = struct {
	PartID   int
	Title    string
	Link     string
	Duration float64
}

// BatchVideoPatch structurally matches videos.studio@1 StudioBatchPatch without cross-leaf imports.
type BatchVideoPatch = struct {
	AddTags      []int64
	RemoveTags   []int64
	Partition    *string
	SubPartition *string
	Visibility   *string
}

// Draft represents a cross-genre cloud manuscript draft with versioned snapshots.
type Draft struct {
	DraftID         string
	AuthorAccountID string
	AuthorUID       int64
	Kind            string
	Title           string
	Summary         string
	Body            string
	CoverAssetKey   string
	Partition       string
	SubPartition    string
	Visibility      string
	Tags            []string
	MediaKeys       []string
	Metadata        map[string]any
	Status          string
	CurrentVersion  int
	CreatedAt       int64
	UpdatedAt       int64
}

// DraftVersion is an immutable auto-save snapshot of a Draft.
type DraftVersion struct {
	VersionID           string
	DraftID             string
	AuthorAccountID     string
	VersionNumber       int
	Title               string
	Summary             string
	Body                string
	CoverAssetKey       string
	Partition           string
	SubPartition        string
	Visibility          string
	Tags                []string
	MediaKeys           []string
	Metadata            map[string]any
	ChangeNote          string
	RestoredFromVersion int
	CreatedAt           int64
}

type SaveDraftInput struct {
	DraftID         string
	AuthorAccountID string
	AuthorUID       int64
	Kind            string
	Title           string
	Summary         string
	Body            string
	CoverAssetKey   string
	Partition       string
	SubPartition    string
	Visibility      string
	Tags            []string
	MediaKeys       []string
	Metadata        map[string]any
	ChangeNote      string
	MaxVersions     int
	Now             int64
}

// Schedule tracks a minute-precision persistent scheduled publishing task.
type Schedule struct {
	ScheduleID      string
	AuthorAccountID string
	AuthorUID       int64
	Kind            string
	TargetID        string
	DraftID         string
	Title           string
	ScheduledAt     int64
	Status          string
	PublishedID     string
	FailureCode     string
	Payload         []byte
	CreatedAt       int64
	UpdatedAt       int64
	PublishedAt     int64
}

type CreateScheduleInput struct {
	AuthorAccountID string
	AuthorUID       int64
	Kind            string
	TargetID        string
	DraftID         string
	Title           string
	ScheduledAt     int64
	Payload         []byte
	Now             int64
}

type UpdateScheduleInput struct {
	ScheduleID      string
	AuthorAccountID string
	ScheduledAt     *int64
	Title           *string
	Payload         []byte
	HasPayload      bool
	Now             int64
}

// SourceReplacement tracks a lossless video stream replacement request and moderation review.
type SourceReplacement struct {
	ReplacementID   string
	VideoUUID       string
	VideoID         int64
	ShortCode       string
	AuthorAccountID string
	AuthorUID       int64
	Parts           []PartSource
	ChangeSummary   string
	Status          string
	ReviewNote      string
	ReviewerID      string
	CreatedAt       int64
	ReviewedAt      int64
}

type CreateSourceReplacementInput struct {
	VideoUUID       string
	VideoID         int64
	ShortCode       string
	AuthorAccountID string
	AuthorUID       int64
	Parts           []PartSource
	ChangeSummary   string
	Now             int64
}

// CoverExperiment represents an A/B dual-cover CTR split test on a work.
type CoverExperiment struct {
	ExperimentID     string
	AuthorAccountID  string
	AuthorUID        int64
	WorkKind         string
	WorkRef          string
	VariantACoverKey string
	VariantBCoverKey string
	TargetSampleSize int64
	Status           string
	ExposuresA       int64
	ClicksA          int64
	ExposuresB       int64
	ClicksB          int64
	WinnerVariant    string
	CTRA             float64
	CTRB             float64
	ZScore           float64
	Confidence       float64
	CreatedAt        int64
	UpdatedAt        int64
	ConcludedAt      int64
}

type CreateCoverExperimentInput struct {
	AuthorAccountID  string
	AuthorUID        int64
	WorkKind         string
	WorkRef          string
	VariantACoverKey string
	VariantBCoverKey string
	TargetSampleSize int64
	Now              int64
}

// CoverAssignment returns the deterministic viewer bucket and cover asset key.
type CoverAssignment struct {
	ExperimentID string
	Variant      string
	CoverKey     string
	Exposures    int64
}

// WatermarkTemplate stores a creator's default composite watermark template.
type WatermarkTemplate struct {
	AuthorAccountID string
	Enabled         bool
	Position        string
	Text            string
	ImageAssetKey   string
	Opacity         float64
	Scale           float64
	UpdatedAt       int64
}

// InteractionItem represents a comment or danmaku row aggregated into the creator studio inbox.
type InteractionItem struct {
	ItemID          string
	AuthorAccountID string
	Kind            string
	WorkKind        string
	WorkRef         string
	WorkTitle       string
	SenderAccountID string
	SenderUID       int64
	SenderName      string
	Body            string
	Unread          bool
	Pinned          bool
	Approved        bool
	Deleted         bool
	CreatedAt       int64
	UpdatedAt       int64
}

type InteractionQuery struct {
	AuthorAccountID string
	Kind            string
	UnreadOnly      bool
	Query           string
	WorkRef         string
	Page            int
	PageSize        int
}

// BlockedWordsConfig stores a creator's personal blocked-words list.
type BlockedWordsConfig struct {
	AuthorAccountID string
	Words           []string
	UpdatedAt       int64
}

// CreatorFilter is the narrow read port exposed via studio.creator-filter@1.0.0.
type CreatorFilter interface {
	MatchesCreatorBlock(ctx context.Context, authorAccountID, text string) (bool, error)
}

// DailyMetric is one pre-aggregated day row in studio-daily-metrics.
type DailyMetric struct {
	Date            string
	AuthorAccountID string
	NewFollowers    int64
	Unfollowers     int64
	NetFollowers    int64
	Impressions     int64
	Views           int64
	Reads           int64
	Likes           int64
	Coins           int64
	Favorites       int64
	Reposts         int64
	Comments        int64
	EngagementRate  float64
}

type MetricTotals struct {
	NewFollowers   int64
	Unfollowers    int64
	NetFollowers   int64
	Impressions    int64
	Views          int64
	Reads          int64
	Likes          int64
	Coins          int64
	Favorites      int64
	Reposts        int64
	Comments       int64
	EngagementRate float64
}

type MetricDelta struct {
	NewFollowers   float64
	Unfollowers    float64
	NetFollowers   float64
	Impressions    float64
	Views          float64
	Reads          float64
	Likes          float64
	Coins          float64
	Favorites      float64
	Reposts        float64
	Comments       float64
	EngagementRate float64
}

type AnalyticsOverview struct {
	Range          string
	Days           int
	StartDate      string
	EndDate        string
	Series         []DailyMetric
	Totals         MetricTotals
	PreviousTotals MetricTotals
	DeltaPercent   MetricDelta
}

type AnalyticsEventInput struct {
	AuthorAccountID string
	Date            string
	WorkKind        string
	WorkRef         string
	NewFollowers    int64
	Unfollowers     int64
	Impressions     int64
	Views           int64
	Reads           int64
	Likes           int64
	Coins           int64
	Favorites       int64
	Reposts         int64
	Comments        int64
	TrafficSource   string
	Device          string
	ActiveHour      *int
	IsReturning     *bool
	InterestTags    []string
	RetentionBucket *int
	WatchClicked    bool
	Now             int64
}

type RetentionBucket struct {
	Percent int
	Viewers int64
	Rate    float64
}

type TrafficSources struct {
	Feed     int64
	Search   int64
	Ranking  int64
	Related  int64
	External int64
	Direct   int64
}

type WorkFunnel struct {
	AuthorAccountID string
	WorkKind        string
	WorkRef         string
	Impressions     int64
	Clicks          int64
	BucketCounts    map[int]int64
	Sources         TrafficSources
	UpdatedAt       int64
}

type WorkFunnelSummary struct {
	WorkKind          string
	WorkRef           string
	Impressions       int64
	Clicks            int64
	CTR               float64
	Buckets           []RetentionBucket
	AvgCompletionRate float64
	Sources           TrafficSources
	UpdatedAt         int64
}

type WorkTelemetryInput struct {
	AuthorAccountID string
	WorkKind        string
	WorkRef         string
	Impressions     int64
	Clicks          int64
	RetentionBucket *int
	TrafficSource   string
	Now             int64
}

type DeviceDistribution struct {
	Web     int64
	IOS     int64
	Android int64
	TV      int64
	Other   int64
}

type NewVsReturning struct {
	NewViewers       int64
	ReturningViewers int64
	NewRatio         float64
	ReturningRatio   float64
}

type InterestTagBucket struct {
	Tag   string
	Count int64
	Ratio float64
}

// AudienceDemographics contains strictly anonymous aggregated audience buckets (zero PII).
type AudienceDemographics struct {
	Range          string
	Days           int
	StartDate      string
	EndDate        string
	ActiveHours    [24]int64
	Devices        DeviceDistribution
	NewVsReturning NewVsReturning
	InterestTags   []InterestTagBucket
	TotalSamples   int64
}

type AudienceProfileDay struct {
	Date             string
	AuthorAccountID  string
	ActiveHours      [24]int64
	Devices          DeviceDistribution
	NewViewers       int64
	ReturningViewers int64
	InterestTags     map[string]int64
	UpdatedAt        int64
}

// ReportExport tracks an async CSV or PDF creator business report export task.
type ReportExport struct {
	ExportID        string
	AuthorAccountID string
	Format          string
	Range           string
	Status          string
	ObjectKey       string
	ContentType     string
	SizeBytes       int64
	JobID           string
	FailureCode     string
	CreatedAt       int64
	UpdatedAt       int64
	CompletedAt     int64
}

// CopyrightDeclaration stores originality and CC license metadata for a work.
type CopyrightDeclaration struct {
	AuthorAccountID string
	WorkKind        string
	WorkRef         string
	Declaration     string
	CCLicense       string
	SourceAuthor    string
	SourceURL       string
	UpdatedAt       int64
}

// FingerprintRecord stores perceptual keyframe hashes and audio energy signature for a work.
type FingerprintRecord struct {
	FingerprintID   string
	AuthorAccountID string
	WorkKind        string
	WorkRef         string
	KeyframeHashes  []string
	AudioSignature  []float64
	CreatedAt       int64
	UpdatedAt       int64
}

// CollisionAlert flags a potential copyright overlap below fingerprintMaxHamming.
type CollisionAlert struct {
	AlertID                string
	OwnerAccountID         string
	SourceWorkKind         string
	SourceWorkRef          string
	MatchedWorkKind        string
	MatchedWorkRef         string
	MatchedAuthorAccountID string
	MinHammingDistance     int
	AudioSimilarity        float64
	Status                 string
	CreatedAt              int64
}

// DMCAClaim tracks a copyright takedown complaint with immutable evidence archive.
type DMCAClaim struct {
	ClaimID               string
	ClaimantAccountID     string
	ClaimantUID           int64
	ClaimantName          string
	ClaimantContact       string
	TargetWorkKind        string
	TargetWorkRef         string
	TargetAuthorAccountID string
	ClaimBasis            string
	EvidenceSnapshot      string
	AttachmentKeys        []string
	Status                string
	ResolutionNote        string
	ResolverID            string
	CreatedAt             int64
	ResolvedAt            int64
}

type CreateDMCAClaimInput struct {
	ClaimantAccountID     string
	ClaimantUID           int64
	ClaimantName          string
	ClaimantContact       string
	TargetWorkKind        string
	TargetWorkRef         string
	TargetAuthorAccountID string
	ClaimBasis            string
	EvidenceSnapshot      string
	AttachmentKeys        []string
	Now                   int64
}

// ExportBundle holds one account's studio records for dataexport.sources@1.
type ExportBundle struct {
	Drafts               []Draft
	Schedules            []Schedule
	SourceReplacements   []SourceReplacement
	CoverExperiments     []CoverExperiment
	WatermarkTemplate    *WatermarkTemplate
	BlockedWords         []string
	Copyrights           []CopyrightDeclaration
	ReportExports        []ReportExport
	DMCAClaims           []DMCAClaim
}

// Store is the persistence contract exposed via studio.store@1.0.0.
type Store interface {
	// 1. Cross-Genre Drafts & Versions
	CreateDraft(ctx context.Context, in SaveDraftInput) (Draft, error)
	UpdateDraft(ctx context.Context, in SaveDraftInput) (Draft, error)
	GetDraft(ctx context.Context, draftID, authorAccountID string) (Draft, error)
	ListDrafts(ctx context.Context, authorAccountID, kind, status string, page, pageSize int) ([]Draft, int64, error)
	DeleteDraft(ctx context.Context, draftID, authorAccountID string) error
	ListDraftVersions(ctx context.Context, draftID, authorAccountID string, page, pageSize int) ([]DraftVersion, int64, error)
	RollbackDraft(ctx context.Context, draftID, authorAccountID string, targetVersion, maxVersions int, now int64) (Draft, error)
	MarkDraftPublished(ctx context.Context, draftID, authorAccountID string, now int64) error

	// 2. Minute-Precision Scheduled Publishing
	CreateSchedule(ctx context.Context, in CreateScheduleInput) (Schedule, error)
	ListSchedules(ctx context.Context, authorAccountID, status string, page, pageSize int) ([]Schedule, int64, error)
	UpdateSchedule(ctx context.Context, in UpdateScheduleInput) (Schedule, error)
	DeleteSchedule(ctx context.Context, scheduleID, authorAccountID string, now int64) error
	ClaimDueSchedules(ctx context.Context, now int64, limit int) ([]Schedule, error)
	CompleteSchedule(ctx context.Context, scheduleID, publishedID string, now int64) error
	FailSchedule(ctx context.Context, scheduleID, failureCode string, now int64) error

	// 3. Lossless Video Source Replacement
	CreateSourceReplacement(ctx context.Context, in CreateSourceReplacementInput) (SourceReplacement, error)
	ListVideoSourceReplacements(ctx context.Context, videoUUID, authorAccountID string, page, pageSize int) ([]SourceReplacement, int64, error)
	ListAdminSourceReplacements(ctx context.Context, status string, page, pageSize int) ([]SourceReplacement, int64, error)
	GetSourceReplacement(ctx context.Context, replacementID string) (SourceReplacement, error)
	MarkSourceReplacementApproved(ctx context.Context, replacementID, reviewerID, reviewNote string, videoID, now int64) (SourceReplacement, error)
	MarkSourceReplacementRejected(ctx context.Context, replacementID, reviewerID, reviewNote string, now int64) (SourceReplacement, error)

	// 4. A/B Cover Experiments & Watermark Template
	CreateCoverExperiment(ctx context.Context, in CreateCoverExperimentInput) (CoverExperiment, error)
	ListCoverExperiments(ctx context.Context, authorAccountID, workKind, workRef string) ([]CoverExperiment, error)
	DeleteCoverExperiments(ctx context.Context, authorAccountID, workKind, workRef string, now int64) (int, error)
	GetCoverExperiment(ctx context.Context, experimentID string) (CoverExperiment, error)
	RecordCoverExposure(ctx context.Context, experimentID, variant string, now int64) (CoverExperiment, error)
	RecordCoverClick(ctx context.Context, experimentID, variant string, now int64) (CoverExperiment, error)
	ConcludeCoverExperiment(ctx context.Context, experimentID, authorAccountID, winner string, ctrA, ctrB, zScore, confidence float64, now int64) (CoverExperiment, error)
	GetWatermarkTemplate(ctx context.Context, authorAccountID string) (WatermarkTemplate, error)
	UpsertWatermarkTemplate(ctx context.Context, tpl WatermarkTemplate) (WatermarkTemplate, error)

	// 6. Centralized Interaction Inbox & Creator Blocked Words
	UpsertInteractionItem(ctx context.Context, item InteractionItem) error
	ListInteractions(ctx context.Context, q InteractionQuery) ([]InteractionItem, int64, error)
	BatchModerateInteractions(ctx context.Context, authorAccountID string, itemIDs []string, action string, now int64) (int, error)
	GetBlockedWords(ctx context.Context, authorAccountID string) (BlockedWordsConfig, error)
	UpsertBlockedWords(ctx context.Context, authorAccountID string, words []string, now int64) (BlockedWordsConfig, error)
	MatchesCreatorBlock(ctx context.Context, authorAccountID, text string) (bool, error)

	// 7, 8, 9. Daily KPI Ledger, Work Retention Funnel, Audience Demographics
	IngestAnalyticsEvent(ctx context.Context, in AnalyticsEventInput) error
	ListDailyMetrics(ctx context.Context, authorAccountID, startDate, endDate string) ([]DailyMetric, error)
	RecordWorkTelemetry(ctx context.Context, in WorkTelemetryInput) (WorkFunnel, error)
	GetWorkFunnel(ctx context.Context, authorAccountID, workKind, workRef string) (WorkFunnel, error)
	ListAudienceProfiles(ctx context.Context, authorAccountID, startDate, endDate string) ([]AudienceProfileDay, error)

	// 10. Async Report Exports
	CreateReportExport(ctx context.Context, authorAccountID, format, dateRange string, now int64) (ReportExport, error)
	SetReportExportJob(ctx context.Context, exportID, jobID string, now int64) error
	GetReportExport(ctx context.Context, exportID, authorAccountID string) (ReportExport, error)
	GetReportExportByID(ctx context.Context, exportID string) (ReportExport, error)
	ListReportExports(ctx context.Context, authorAccountID string, page, pageSize int) ([]ReportExport, int64, error)
	MarkReportExportRunning(ctx context.Context, exportID string, now int64) error
	CompleteReportExport(ctx context.Context, exportID, objectKey, contentType string, sizeBytes, now int64) error
	FailReportExport(ctx context.Context, exportID, failureCode string, now int64) error

	// 11. Copyright, Fingerprints, Collision Alerts & DMCA Claims
	GetCopyrightDeclaration(ctx context.Context, workKind, workRef string) (CopyrightDeclaration, bool, error)
	UpsertCopyrightDeclaration(ctx context.Context, decl CopyrightDeclaration) (CopyrightDeclaration, error)
	UpsertFingerprint(ctx context.Context, rec FingerprintRecord) (FingerprintRecord, error)
	ListOtherFingerprints(ctx context.Context, excludeWorkKind, excludeWorkRef string, limit int) ([]FingerprintRecord, error)
	CreateCollisionAlert(ctx context.Context, alert CollisionAlert) (CollisionAlert, error)
	ListCollisionAlerts(ctx context.Context, ownerAccountID string, page, pageSize int) ([]CollisionAlert, int64, error)
	CreateDMCAClaim(ctx context.Context, in CreateDMCAClaimInput) (DMCAClaim, error)
	ListMyDMCAClaims(ctx context.Context, claimantAccountID string, page, pageSize int) ([]DMCAClaim, int64, error)
	ListAdminDMCAClaims(ctx context.Context, status string, page, pageSize int) ([]DMCAClaim, int64, error)
	ResolveDMCAClaim(ctx context.Context, claimID, status, resolutionNote, resolverID string, now int64) (DMCAClaim, error)

	// 12. Account Lifecycle
	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}
