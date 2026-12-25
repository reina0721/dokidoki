// Package api defines pure domain models, sentinel errors, narrow cross-leaf ports,
// and storage contracts for two-level channel partitions, personalized For-You feeds,
// similar content recall, real-time negative feedback, multi-window rankings,
// newbie cold-start pools, editorial weekly picks, hourly surging charts, and nearby discovery.
package api

import (
	"context"
	"errors"
)

const (
	// Content kinds indexed in discovery.
	KindVideo      = "video"
	KindArticle    = "article"
	KindMoment     = "moment"
	KindCirclePost = "circle_post"
	KindActivity   = "activity"

	// Item lifecycle statuses.
	ItemStatusActive   = "active"
	ItemStatusHidden   = "hidden"
	ItemStatusArchived = "archived"

	// Interaction signal kinds.
	SignalImpression = "impression"
	SignalClick      = "click"
	SignalLike       = "like"
	SignalCoin       = "coin"
	SignalFavorite   = "favorite"
	SignalComplete   = "complete"

	// Negative feedback actions.
	FeedbackNotInterested  = "not_interested"
	FeedbackLessFromAuthor = "less_from_author"
	FeedbackBlockTag       = "block_tag"
	FeedbackBlockTopic     = "block_topic"

	// Precomputed ranking board identifiers.
	BoardDaily       = "daily"
	Board3Day        = "3day"
	BoardWeekly      = "weekly"
	BoardPartition   = "partition"
	BoardMomentsHot  = "moments_hot"
	BoardArticlesHot = "articles_hot"

	// Weekly pick issue statuses.
	WeeklyPickDraft     = "draft"
	WeeklyPickPublished = "published"
)

var (
	ErrPartitionNotFound    = errors.New("partition not found")
	ErrPartitionSlugTaken   = errors.New("partition slug already exists")
	ErrPartitionHasChildren = errors.New("partition has child sub-partitions")
	ErrParentPartitionBad   = errors.New("parent partition not found or not level 1")
	ErrItemNotFound         = errors.New("discovery item not found")
	ErrFeedbackNotFound     = errors.New("negative feedback not found")
	ErrWeeklyPickNotFound   = errors.New("weekly pick issue not found")
	ErrWeeklyPickExists     = errors.New("weekly pick issue number already exists")
	ErrInvalidInput         = errors.New("invalid discovery input")
)

// PartitionInfo is an unnamed struct alias exposed via discovery.partitions@1
// so sibling content leaves can validate partition/sub-partition slugs without cross-leaf imports.
type PartitionInfo = struct {
	Slug        string
	ParentSlug  string
	Level       int
	Titles      map[string]string
	Description string
	Icon        string
	SortOrder   int
	Visible     bool
	AgeRating   string
}

// Partitions is the narrow read port exposed via discovery.partitions@1.
type Partitions interface {
	ValidatePartition(ctx context.Context, partitionSlug, subPartitionSlug string) (bool, error)
	GetPartitionBySlug(ctx context.Context, slug string) (PartitionInfo, bool, error)
	ListVisiblePartitions(ctx context.Context) ([]PartitionInfo, error)
}

// CatalogItemInput is an unnamed struct alias exposed via discovery.catalog@1
// so sibling content leaves can index works into discovery-items without cross-leaf imports.
type CatalogItemInput = struct {
	Kind            string
	TargetID        string
	ShortCode       string
	Title           string
	Summary         string
	CoverURL        string
	AuthorAccountID string
	AuthorUID       int64
	AuthorFollowers int64
	Partition       string
	SubPartition    string
	Tags            []string
	Topics          []string
	AgeRating       string
	YouthApproved   bool
	Status          string
	Views           int64
	Likes           int64
	Coins           int64
	Favorites       int64
	Comments        int64
	Reposts         int64
	DemotionFactor  float64
	PublishedAt     int64
}

// Catalog is the narrow write port exposed via discovery.catalog@1.
type Catalog interface {
	UpsertCatalogItem(ctx context.Context, in CatalogItemInput) error
	RemoveCatalogItem(ctx context.Context, kind, targetID string) error
}

// Partition represents one level-1 or level-2 channel partition document.
type Partition struct {
	Slug        string
	ParentSlug  string
	Level       int
	Titles      map[string]string
	Description string
	Icon        string
	SortOrder   int
	Visible     bool
	AgeRating   string
	CreatedAt   int64
	UpdatedAt   int64
}

// PartitionPatch updates mutable fields on an existing partition.
type PartitionPatch struct {
	ParentSlug  *string
	Titles      map[string]string
	Description *string
	Icon        *string
	SortOrder   *int
	Visible     *bool
	AgeRating   *string
	UpdatedAt   int64
}

// DiscoveryItem is a normalized indexable work stored in discovery-items.
type DiscoveryItem struct {
	ItemKey         string // "<kind>:<targetId>"
	Kind            string
	TargetID        string
	ShortCode       string
	Title           string
	Summary         string
	CoverURL        string
	AuthorAccountID string
	AuthorUID       int64
	AuthorFollowers int64
	Partition       string
	SubPartition    string
	Tags            []string
	Topics          []string
	AgeRating       string
	YouthApproved   bool
	Status          string
	Views           int64
	Likes           int64
	Coins           int64
	Favorites       int64
	Comments        int64
	Reposts         int64
	DemotionFactor  float64 // 0..1 optional penalty (0 = no penalty, 0.5 = 50% downrank)
	HotScore        float64
	PublishedAt     int64
	UpdatedAt       int64
}

// Interaction records one user engagement signal in discovery-interactions.
type Interaction struct {
	AccountID    string
	ItemKey      string
	Kind         string
	TargetID     string
	Signal       string
	Weight       float64
	Partition    string
	SubPartition string
	Tags         []string
	CreatedAt    int64
}

// Exposure records a recently served recommendation in discovery-exposures for deduplication.
type Exposure struct {
	AccountID string
	ItemKey   string
	ServedAt  int64
	ExpiresAt int64
}

// NegativeSignal captures one real-time user negative feedback rule in user-negative-signals.
type NegativeSignal struct {
	FeedbackID      string
	AccountID       string
	Action          string
	TargetKind      string
	TargetID        string
	AuthorAccountID string
	AuthorUID       int64
	Tag             string
	Topic           string
	CreatedAt       int64
}

// RankingEntry is one precomputed row in discovery-rankings.
type RankingEntry struct {
	Board     string
	Partition string
	Rank      int
	ItemKey   string
	Kind      string
	TargetID  string
	Score     float64
	Item      DiscoveryItem
	UpdatedAt int64
}

// HourlySnapshot records hourly cumulative counters and 1-hour engagement velocity in discovery-hourly-snapshots.
type HourlySnapshot struct {
	ItemKey        string
	Kind           string
	TargetID       string
	Partition      string
	HourBucket     int64 // UnixMilli truncated to the start of the UTC hour
	Views          int64
	Likes          int64
	Coins          int64
	Favorites      int64
	Comments       int64
	Reposts        int64
	DeltaViews     int64
	DeltaLikes     int64
	DeltaCoins     int64
	DeltaFavorites int64
	DeltaComments  int64
	DeltaReposts   int64
	VelocityScore  float64
	UpdatedAt      int64
}

// SurgingEntry pairs an hourly velocity snapshot with its full discovery item metadata.
type SurgingEntry struct {
	Rank           int
	Item           DiscoveryItem
	VelocityScore  float64
	DeltaViews     int64
	DeltaLikes     int64
	DeltaCoins     int64
	DeltaFavorites int64
	DeltaComments  int64
	DeltaReposts   int64
	HourBucket     int64
}

// WeeklyPickItem is one curated work with an editorial blurb inside a Weekly Picks issue.
type WeeklyPickItem struct {
	Kind           string
	TargetID       string
	EditorialBlurb string
	Badge          string
	SortOrder      int
	Item           *DiscoveryItem
}

// WeeklyPickIssue is an editorial Weekly Picks ("每周必看") issue in discovery-weekly-picks.
type WeeklyPickIssue struct {
	IssueNumber int
	Title       string
	Subtitle    string
	CoverURL    string
	Status      string
	PublishedAt int64
	EditorID    string
	Items       []WeeklyPickItem
	CreatedAt   int64
	UpdatedAt   int64
}

// WeeklyPickPatch updates mutable fields on an editorial Weekly Picks issue.
type WeeklyPickPatch struct {
	Title       *string
	Subtitle    *string
	CoverURL    *string
	Status      *string
	PublishedAt *int64
	Items       []WeeklyPickItem
	ItemsSet    bool
	EditorID    string
	UpdatedAt   int64
}

// GeoItem is a geo-tagged moment, activity, or work stored in discovery-geo-items.
type GeoItem struct {
	GeoItemID       string
	Kind            string
	TargetID        string
	Title           string
	Summary         string
	CoverURL        string
	AuthorAccountID string
	AuthorUID       int64
	CityCode        string
	PlaceName       string
	Lat             float64
	Lng             float64
	GeoHash4        string
	GeoHash5        string
	GeoHash6        string
	GeoHash9        string
	Tags            []string
	Topics          []string
	AgeRating       string
	YouthApproved   bool
	CreatedAt       int64
	UpdatedAt       int64
}

// ItemQuery filters candidate discovery items from discovery-items.
type ItemQuery struct {
	Kind          string
	Partition     string
	SubPartition  string
	MaxFollowers  *int64
	MinPublished  int64
	YouthOnly     bool
	ExcludeKeys   []string
	Limit         int
	SortByHot     bool
}

// AdminItemQuery filters all discovery catalog items (including hidden/archived) for administrative curation.
type AdminItemQuery struct {
	Kind      string
	Partition string
	Status    string
	Query     string
	Page      int
	PageSize  int
}

// RankingQuery fetches precomputed leaderboard rows from discovery-rankings.
type RankingQuery struct {
	Board     string
	Partition string
	YouthOnly bool
	Page      int
	PageSize  int
}

// NearbyQuery queries geo-tagged items by 9 GeoHash cells or cityCode.
type NearbyQuery struct {
	Precision int
	Cells     []string
	CityCode  string
	Kind      string
	YouthOnly bool
	Limit     int
}

// ExportBundle captures all user-owned discovery data for dataexport.sources@1.
type ExportBundle struct {
	Interactions    []Interaction
	Exposures       []Exposure
	NegativeSignals []NegativeSignal
	GeoItems        []GeoItem
}

// Store defines the complete persistence contract owned by domains.discovery.
type Store interface {
	Partitions
	Catalog

	// Two-level channel partitions.
	ListPartitions(ctx context.Context, includeHidden bool) ([]Partition, error)
	GetPartition(ctx context.Context, slug string) (Partition, error)
	CreatePartition(ctx context.Context, p Partition) (Partition, error)
	UpdatePartition(ctx context.Context, slug string, patch PartitionPatch) (Partition, error)
	DeletePartition(ctx context.Context, slug string) error

	// Discovery catalog items & interactions.
	UpsertItem(ctx context.Context, item DiscoveryItem) (DiscoveryItem, error)
	DeleteItem(ctx context.Context, kind, targetID string) error
	GetItem(ctx context.Context, kind, targetID string) (DiscoveryItem, error)
	GetItemByRef(ctx context.Context, kind, ref string) (DiscoveryItem, error)
	BatchGetItems(ctx context.Context, itemKeys []string) (map[string]DiscoveryItem, error)
	ListCandidateItems(ctx context.Context, q ItemQuery) ([]DiscoveryItem, error)
	ListAdminItems(ctx context.Context, q AdminItemQuery) ([]DiscoveryItem, int64, error)
	RecordSignal(ctx context.Context, inter Interaction) error
	ListUserInteractions(ctx context.Context, accountID string, limit int) ([]Interaction, error)
	ListItemCoInteractions(ctx context.Context, itemKeys []string, excludeAccountID string, limit int) ([]Interaction, error)

	// Exposure deduplication.
	ListRecentExposures(ctx context.Context, accountID string, sinceMillis int64) ([]string, error)
	RecordExposures(ctx context.Context, exposures []Exposure) error

	// Real-time negative feedback.
	CreateNegativeSignal(ctx context.Context, sig NegativeSignal) (NegativeSignal, error)
	ListNegativeSignals(ctx context.Context, accountID string, page, pageSize int) ([]NegativeSignal, int64, error)
	ListAllNegativeSignals(ctx context.Context, accountID string) ([]NegativeSignal, error)
	DeleteNegativeSignal(ctx context.Context, accountID, feedbackID string) error

	// Multi-window rankings & hourly snapshots.
	ReplaceBoardRankings(ctx context.Context, board, partition string, entries []RankingEntry) error
	ListRankings(ctx context.Context, q RankingQuery) ([]RankingEntry, int64, error)
	GetLatestHourlySnapshots(ctx context.Context, itemKeys []string) (map[string]HourlySnapshot, error)
	UpsertHourlySnapshots(ctx context.Context, snapshots []HourlySnapshot) error
	ListSurgingSnapshots(ctx context.Context, kind, partition string, hourBucket int64, limit int) ([]HourlySnapshot, error)

	// Editorial Weekly Picks.
	CreateWeeklyPick(ctx context.Context, issue WeeklyPickIssue) (WeeklyPickIssue, error)
	GetWeeklyPick(ctx context.Context, issueNumber int, includeDraft bool) (WeeklyPickIssue, error)
	ListWeeklyPicks(ctx context.Context, includeDraft bool, page, pageSize int) ([]WeeklyPickIssue, int64, error)
	UpdateWeeklyPick(ctx context.Context, issueNumber int, patch WeeklyPickPatch) (WeeklyPickIssue, error)
	DeleteWeeklyPick(ctx context.Context, issueNumber int) error

	// Nearby GeoHash / city-code discovery.
	CreateGeoItem(ctx context.Context, item GeoItem) (GeoItem, error)
	QueryNearbyGeoItems(ctx context.Context, q NearbyQuery) ([]GeoItem, error)

	// Export & account anonymization/cleanup.
	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}

// MakeItemKey constructs the canonical composite key "<kind>:<targetId>".
func MakeItemKey(kind, targetID string) string {
	return kind + ":" + targetID
}
