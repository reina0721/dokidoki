// Package api defines the pure domain models, sentinel errors, validation helpers,
// and persistence contract owned by domains.operations.
package api

import (
	"context"
	"errors"
	"strings"
)

const (
	// Placement kinds.
	PlacementKindBanner            = "banner"
	PlacementKindPartitionFeatured = "partition_featured"
	PlacementKindPopupNotice       = "popup_notice"

	// Contest statuses.
	ContestStatusDraft    = "draft"
	ContestStatusOpen     = "open"
	ContestStatusJudging  = "judging"
	ContestStatusSettled  = "settled"
	ContestStatusArchived = "archived"

	// Contest enrollment sources & reward statuses.
	EnrollmentSourceManual  = "manual"
	EnrollmentSourceTagSync = "tag_sync"
	RewardStatusPending     = "pending"
	RewardStatusIssued      = "issued"

	// Contest coin credit statuses in contest-reward-ledger.
	CreditStatusCredited      = "credited"
	CreditStatusSkippedNoPort = "skipped_no_ledger"
	CreditStatusNotApplicable = "not_applicable"
	CreditStatusFailed        = "failed"

	// Editorial CMS document types.
	DocTypeAnnouncement = "announcement"
	DocTypeChangelog    = "changelog"
	DocTypeHelpDoc      = "help_doc"

	// Support ticket categories.
	TicketCategoryBug        = "bug"
	TicketCategoryAccount    = "account"
	TicketCategoryContent    = "content"
	TicketCategoryBilling    = "billing"
	TicketCategorySuggestion = "suggestion"
	TicketCategoryOther      = "other"

	// Support ticket statuses.
	TicketStatusOpen        = "open"
	TicketStatusInProgress  = "in_progress"
	TicketStatusWaitingUser = "waiting_user"
	TicketStatusResolved    = "resolved"
	TicketStatusClosed      = "closed"

	// Support ticket priorities.
	TicketPriorityLow    = "low"
	TicketPriorityNormal = "normal"
	TicketPriorityHigh   = "high"
	TicketPriorityUrgent = "urgent"

	// Support ticket message author roles.
	TicketAuthorUser  = "user"
	TicketAuthorStaff = "staff"

	// Status page monitored subsystem components.
	ComponentDatabase      = "database"
	ComponentObjectStorage = "object_storage"
	ComponentSearch        = "search"
	ComponentJobs          = "jobs"
	ComponentRealtime      = "realtime"
	ComponentOverall       = "overall"

	// Subsystem health levels.
	HealthOperational = "operational"
	HealthDegraded    = "degraded"
	HealthOutage      = "outage"

	// Status incident severities.
	IncidentSeverityMinor       = "minor"
	IncidentSeverityMajor       = "major"
	IncidentSeverityCritical    = "critical"
	IncidentSeverityMaintenance = "maintenance"

	// Status incident statuses.
	IncidentStatusInvestigating = "investigating"
	IncidentStatusIdentified    = "identified"
	IncidentStatusMonitoring    = "monitoring"
	IncidentStatusResolved      = "resolved"

	// Background job identifiers for periodic subsystem health sampling.
	JobKindHealthSample     = "operations.health-sample"
	JobIDHealthSampleSched  = "operations.health-sample-schedule"
	CoinReasonContestReward = "contest_reward"
	SystemTreasuryAccount   = "system:treasury"

	// Validation bounds.
	MaxTitleRunes         = 200
	MaxSubtitleRunes      = 400
	MaxSummaryRunes       = 600
	MaxDescriptionRunes   = 5000
	MaxMarkdownRunes      = 100000
	MaxTicketBodyRunes    = 10000
	MaxURLRunes           = 1024
	MaxSlugLen            = 64
	MaxCategoryLen        = 64
	MaxVersionTagLen      = 64
	MaxLocaleLen          = 32
	MaxWorkRefLen         = 128
	MaxWorkTypeLen        = 32
	MaxTagNameRunes       = 48
	MaxContestTags        = 32
	MaxRewardTiers        = 32
	MaxSyncBatchSize      = 200
	MaxFrequencyCapHours  = 8760
	MaxIncidentUpdateMsg  = 4000
	StatusRecentSampleCap = 24
)

var (
	ErrInvalidInput            = errors.New("invalid operations input")
	ErrPlacementNotFound       = errors.New("placement not found")
	ErrContestNotFound         = errors.New("contest not found")
	ErrContestSlugTaken        = errors.New("contest slug already exists")
	ErrContestNotOpen          = errors.New("contest is not accepting submissions")
	ErrContestInvalidStatus    = errors.New("contest status does not allow this operation")
	ErrContestEntryLimit       = errors.New("contest submission limit reached for user")
	ErrContestEntryExists      = errors.New("work is already enrolled in this contest")
	ErrContestEntryNotFound    = errors.New("contest entry not found")
	ErrDocNotFound             = errors.New("editorial document not found")
	ErrDocSlugTaken            = errors.New("editorial document slug already exists")
	ErrTicketNotFound          = errors.New("support ticket not found")
	ErrTicketForbidden         = errors.New("support ticket access denied")
	ErrTicketClosed            = errors.New("support ticket is closed")
	ErrSupportDailyLimit       = errors.New("daily support ticket limit exceeded")
	ErrIncidentNotFound        = errors.New("status incident not found")
	ErrStorageUnavailable      = errors.New("operations storage unavailable")
)

// NormalizeSlug trims and lowercases an identifier slug.
func NormalizeSlug(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// ValidSlug reports whether slug is a lowercase ASCII identifier (1..64 chars).
func ValidSlug(slug string) bool {
	if len(slug) == 0 || len(slug) > MaxSlugLen {
		return false
	}
	for i, r := range slug {
		isLower := r >= 'a' && r <= 'z'
		isDigit := r >= '0' && r <= '9'
		if i == 0 && !isLower && !isDigit {
			return false
		}
		if !isLower && !isDigit && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// ValidSafeURL reports whether raw is empty or a safe relative or http(s) URL.
func ValidSafeURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return true
	}
	if len(raw) > MaxURLRunes {
		return false
	}
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		return true
	}
	lower := strings.ToLower(raw)
	return strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://")
}

// ValidPlacementKind reports whether k is a supported placement kind.
func ValidPlacementKind(k string) bool {
	switch k {
	case PlacementKindBanner, PlacementKindPartitionFeatured, PlacementKindPopupNotice:
		return true
	default:
		return false
	}
}

// ValidContestStatus reports whether s is a supported contest lifecycle status.
func ValidContestStatus(s string) bool {
	switch s {
	case ContestStatusDraft, ContestStatusOpen, ContestStatusJudging, ContestStatusSettled, ContestStatusArchived:
		return true
	default:
		return false
	}
}

// ValidDocType reports whether t is a supported editorial CMS document type.
func ValidDocType(t string) bool {
	switch t {
	case DocTypeAnnouncement, DocTypeChangelog, DocTypeHelpDoc:
		return true
	default:
		return false
	}
}

// ValidTicketCategory reports whether c is a supported support ticket category.
func ValidTicketCategory(c string) bool {
	switch c {
	case TicketCategoryBug, TicketCategoryAccount, TicketCategoryContent, TicketCategoryBilling, TicketCategorySuggestion, TicketCategoryOther:
		return true
	default:
		return false
	}
}

// ValidTicketStatus reports whether s is a supported support ticket status.
func ValidTicketStatus(s string) bool {
	switch s {
	case TicketStatusOpen, TicketStatusInProgress, TicketStatusWaitingUser, TicketStatusResolved, TicketStatusClosed:
		return true
	default:
		return false
	}
}

// ValidTicketPriority reports whether p is a supported support ticket priority.
func ValidTicketPriority(p string) bool {
	switch p {
	case TicketPriorityLow, TicketPriorityNormal, TicketPriorityHigh, TicketPriorityUrgent:
		return true
	default:
		return false
	}
}

// ValidComponent reports whether c is one of the monitored status components (excluding or including overall).
func ValidComponent(c string, allowOverall bool) bool {
	switch c {
	case ComponentDatabase, ComponentObjectStorage, ComponentSearch, ComponentJobs, ComponentRealtime:
		return true
	case ComponentOverall:
		return allowOverall
	default:
		return false
	}
}

// MonitoredComponents returns the ordered list of individual subsystem components.
func MonitoredComponents() []string {
	return []string{
		ComponentDatabase,
		ComponentObjectStorage,
		ComponentSearch,
		ComponentJobs,
		ComponentRealtime,
	}
}

// ValidHealthStatus reports whether s is a supported health probe status.
func ValidHealthStatus(s string) bool {
	switch s {
	case HealthOperational, HealthDegraded, HealthOutage:
		return true
	default:
		return false
	}
}

// ValidIncidentSeverity reports whether s is a supported incident severity.
func ValidIncidentSeverity(s string) bool {
	switch s {
	case IncidentSeverityMinor, IncidentSeverityMajor, IncidentSeverityCritical, IncidentSeverityMaintenance:
		return true
	default:
		return false
	}
}

// ValidIncidentStatus reports whether s is a supported incident lifecycle status.
func ValidIncidentStatus(s string) bool {
	switch s {
	case IncidentStatusInvestigating, IncidentStatusIdentified, IncidentStatusMonitoring, IncidentStatusResolved:
		return true
	default:
		return false
	}
}

// --- 1. Placements (Homepage Banners, Partition Featured, Site-Wide Popups) ---

type Placement struct {
	ID                string
	Kind              string
	PartitionID       string
	Title             string
	Subtitle          string
	ImageURL          string
	LinkURL           string
	Priority          int
	Locale            string
	Enabled           bool
	StartAt           int64
	EndAt             int64
	Dismissible       bool
	FrequencyCapHours int
	CreatedAt         int64
	UpdatedAt         int64
	UpdatedBy         string
}

type PlacementPatch struct {
	Kind              *string
	PartitionID       *string
	Title             *string
	Subtitle          *string
	ImageURL          *string
	LinkURL           *string
	Priority          *int
	Locale            *string
	Enabled           *bool
	StartAt           *int64
	EndAt             *int64
	Dismissible       *bool
	FrequencyCapHours *int
	UpdatedAt         int64
	UpdatedBy         string
}

type ListPlacementsQuery struct {
	Kind        string
	PartitionID string
	Locale      string
	Enabled     *bool
	Page        int
	PageSize    int
}

// --- 2. Themed Submission Contests & Incentive Campaigns ---

type RewardTier struct {
	RankFrom  int
	RankTo    int
	Coins     int64
	BadgeCode string
	Title     string
}

type Contest struct {
	ID                 string
	Slug               string
	Title              string
	Description        string
	CoverURL           string
	TagNames           []string
	Status             string
	StartAt            int64
	EndAt              int64
	JudgeWeightPercent int
	PrizePoolCoins     int64
	RewardTiers        []RewardTier
	EntryCount         int64
	CreatedAt          int64
	UpdatedAt          int64
	UpdatedBy          string
	SettledAt          int64
}

type ContestPatch struct {
	Title              *string
	Description        *string
	CoverURL           *string
	TagNames           []string
	TagNamesSet        bool
	Status             *string
	StartAt            *int64
	EndAt              *int64
	JudgeWeightPercent *int
	PrizePoolCoins     *int64
	RewardTiers        []RewardTier
	RewardTiersSet     bool
	UpdatedAt          int64
	UpdatedBy          string
}

type ListContestsQuery struct {
	Status   string
	Page     int
	PageSize int
}

type ContestEntry struct {
	ID               string
	ContestID        string
	WorkType         string
	WorkRef          string
	WorkTitle        string
	MatchedTags      []string
	AuthorAccountID  string
	AuthorUID        int64
	EnrollmentSource string
	PopularityScore  float64
	JudgeScore       float64
	FinalScore       float64
	Rank             int
	RewardStatus     string
	SubmittedAt      int64
	UpdatedAt        int64
	ScoredBy         string
	ScoredAt         int64
}

type SubmitContestEntryInput struct {
	ContestID        string
	WorkType         string
	WorkRef          string
	WorkTitle        string
	MatchedTags      []string
	AuthorAccountID  string
	AuthorUID        int64
	EnrollmentSource string
	PopularityScore  float64
	Now              int64
}

type SyncContestCandidate struct {
	WorkType        string
	WorkRef         string
	WorkTitle       string
	AuthorAccountID string
	AuthorUID       int64
	Tags            []string
	PopularityScore float64
}

type SyncContestEntriesInput struct {
	ContestID        string
	Candidates       []SyncContestCandidate
	RequireTagMatch  bool
	UpdatePopularity bool
	AdminAccountID   string
	Now              int64
}

type SyncContestEntriesResult struct {
	ContestID string
	Enrolled  int
	Updated   int
	Skipped   int
	Entries   []ContestEntry
}

type ScoreContestEntryInput struct {
	ContestID       string
	EntryID         string
	JudgeScore      float64
	PopularityScore *float64
	JudgeAccountID  string
	Now             int64
}

type ContestRewardRecord struct {
	ID           string
	ContestID    string
	EntryID      string
	AccountID    string
	UID          int64
	Rank         int
	TierTitle    string
	Coins        int64
	BadgeCode    string
	CoinTxID     string
	CoinEntryID  string
	CreditStatus string
	IssuedAt     int64
	IssuedBy     string
}

type SettleContestOutcome struct {
	ContestID        string
	Status           string
	RankedCount      int
	NewlyIssued      int
	AlreadyIssued    int
	TotalCoinsIssued int64
	Rewards          []ContestRewardRecord
	SettledAt        int64
}

type ListContestEntriesQuery struct {
	ContestID string
	Page      int
	PageSize  int
}

// --- 3A. Editorial CMS (Announcements, Changelogs, Help Center Docs) ---

type EditorialDoc struct {
	ID           string
	DocType      string
	Slug         string
	Category     string
	VersionTag   string
	Title        string
	Summary      string
	BodyMarkdown string
	Pinned       bool
	Published    bool
	PublishedAt  int64
	Locale       string
	CreatedAt    int64
	UpdatedAt    int64
	UpdatedBy    string
}

type EditorialDocPatch struct {
	DocType      *string
	Slug         *string
	Category     *string
	VersionTag   *string
	Title        *string
	Summary      *string
	BodyMarkdown *string
	Pinned       *bool
	Published    *bool
	PublishedAt  *int64
	Locale       *string
	UpdatedAt    int64
	UpdatedBy    string
}

type ListEditorialDocsQuery struct {
	DocType       string
	Category      string
	Query         string
	Locale        string
	PublishedOnly bool
	Published     *bool
	Page          int
	PageSize      int
}

// --- 3B. User Feedback & Support Tickets ---

type SupportTicket struct {
	ID           string
	AccountID    string
	UID          int64
	Category     string
	Subject      string
	Status       string
	Priority     string
	Assignee     string
	MessageCount int
	LastReplyAt  int64
	CreatedAt    int64
	UpdatedAt    int64
	ClosedAt     int64
}

type SupportTicketMessage struct {
	ID              string
	TicketID        string
	AuthorAccountID string
	AuthorUID       int64
	AuthorRole      string
	Body            string
	InternalNote    bool
	CreatedAt       int64
}

type CreateSupportTicketInput struct {
	AccountID string
	UID       int64
	Category  string
	Subject   string
	Priority  string
	Body      string
	Now       int64
}

type ListSupportTicketsQuery struct {
	AccountID string
	UID       *int64
	Query     string
	Status    string
	Category  string
	Priority  string
	Assignee  string
	Page      int
	PageSize  int
}

type UpdateSupportTicketPatch struct {
	Assignee  *string
	Status    *string
	Priority  *string
	UpdatedAt int64
}

type AddTicketMessageInput struct {
	TicketID        string
	AuthorAccountID string
	AuthorUID       int64
	AuthorRole      string
	Body            string
	InternalNote    bool
	NewStatus       *string
	Now             int64
}

// --- 4. External Status Page (Health History & Incident Notices) ---

type HealthSample struct {
	ID        string
	Component string
	Status    string
	LatencyMs int64
	ProbeCode string
	SampledAt int64
}

type IncidentUpdate struct {
	ID        string
	Status    string
	Message   string
	CreatedAt int64
	Author    string
}

type StatusIncident struct {
	ID                 string
	Title              string
	Severity           string
	Status             string
	AffectedComponents []string
	Updates            []IncidentUpdate
	StartedAt          int64
	ResolvedAt         int64
	CreatedAt          int64
	UpdatedAt          int64
}

type CreateIncidentInput struct {
	Title              string
	Severity           string
	Status             string
	AffectedComponents []string
	Message            string
	Author             string
	StartedAt          int64
	Now                int64
}

type AddIncidentUpdateInput struct {
	IncidentID string
	Status     string
	Message    string
	Author     string
	Now        int64
}

type UpdateIncidentPatch struct {
	Title              *string
	Severity           *string
	Status             *string
	AffectedComponents []string
	ComponentsSet      bool
	UpdatedAt          int64
}

type ListIncidentsQuery struct {
	Status     string
	ActiveOnly bool
	Page       int
	PageSize   int
}

// --- Lifecycle Export Bundle ---

type ExportBundle struct {
	Tickets        []SupportTicket
	TicketMessages []SupportTicketMessage
	ContestEntries []ContestEntry
}

// Store is the persistence and business contract provided as operations.store@1.0.0.
type Store interface {
	// Placements
	ListEnabledPlacements(ctx context.Context) ([]Placement, error)
	ListPlacementsAdmin(ctx context.Context, q ListPlacementsQuery) ([]Placement, int64, error)
	CreatePlacement(ctx context.Context, in Placement) (Placement, error)
	UpdatePlacement(ctx context.Context, placementID string, patch PlacementPatch) (Placement, error)
	DeletePlacement(ctx context.Context, placementID string) error

	// Contests
	ListContests(ctx context.Context, q ListContestsQuery) ([]Contest, int64, error)
	GetContest(ctx context.Context, contestID string) (Contest, error)
	CreateContest(ctx context.Context, in Contest) (Contest, error)
	UpdateContest(ctx context.Context, contestID string, patch ContestPatch) (Contest, error)
	ListContestEntries(ctx context.Context, q ListContestEntriesQuery) ([]ContestEntry, int64, error)
	SubmitContestEntry(ctx context.Context, in SubmitContestEntryInput) (ContestEntry, error)
	SyncContestEntries(ctx context.Context, in SyncContestEntriesInput) (SyncContestEntriesResult, error)
	ScoreContestEntry(ctx context.Context, in ScoreContestEntryInput) (ContestEntry, error)
	SettleContest(ctx context.Context, contestID, adminAccountID string, now int64) (SettleContestOutcome, error)
	ListContestRewards(ctx context.Context, contestID string) ([]ContestRewardRecord, error)

	// Editorial CMS
	ListEditorialDocs(ctx context.Context, q ListEditorialDocsQuery) ([]EditorialDoc, int64, error)
	GetEditorialDocByID(ctx context.Context, docID string, docType string, publishedOnly bool) (EditorialDoc, error)
	GetEditorialDocBySlug(ctx context.Context, docType, slug, locale string, publishedOnly bool) (EditorialDoc, error)
	CreateEditorialDoc(ctx context.Context, in EditorialDoc) (EditorialDoc, error)
	UpdateEditorialDoc(ctx context.Context, docID string, patch EditorialDocPatch) (EditorialDoc, error)
	DeleteEditorialDoc(ctx context.Context, docID string) error

	// Support Tickets
	CreateSupportTicket(ctx context.Context, in CreateSupportTicketInput) (SupportTicket, SupportTicketMessage, error)
	ListSupportTickets(ctx context.Context, q ListSupportTicketsQuery) ([]SupportTicket, int64, error)
	GetSupportTicket(ctx context.Context, ticketID string, includeInternal bool) (SupportTicket, []SupportTicketMessage, error)
	UpdateSupportTicket(ctx context.Context, ticketID string, patch UpdateSupportTicketPatch) (SupportTicket, error)
	AddSupportTicketMessage(ctx context.Context, in AddTicketMessageInput) (SupportTicket, SupportTicketMessage, error)

	// Status Page & Health Sampling
	PingDatabase(ctx context.Context) (latencyMs int64, err error)
	RecordHealthSamples(ctx context.Context, samples []HealthSample) error
	LatestSampleTimestamp(ctx context.Context, component string) (int64, error)
	ListHealthSamplesSince(ctx context.Context, sinceMs int64) ([]HealthSample, error)
	ListIncidents(ctx context.Context, q ListIncidentsQuery) ([]StatusIncident, int64, error)
	CreateIncident(ctx context.Context, in CreateIncidentInput) (StatusIncident, error)
	AddIncidentUpdate(ctx context.Context, in AddIncidentUpdateInput) (StatusIncident, error)
	UpdateIncident(ctx context.Context, incidentID string, patch UpdateIncidentPatch) (StatusIncident, error)

	// Lifecycle (Export & Cleanup)
	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}
