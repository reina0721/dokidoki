package api

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
)

var (
	ErrNotFound             = errors.New("profile not found")
	ErrUsernameTaken        = errors.New("username already taken")
	ErrBlocked              = errors.New("profile blocked")
	ErrWorkNotFound         = errors.New("pinned work not found")
	ErrWorkNotOwned         = errors.New("pinned work is not owned by user")
	ErrExternalLinkNotFound = errors.New("external link not found")
)

// ProfileCard is the narrow public projection exposed via profiles.cards@1 so sibling
// domains (comments, history, blocking, relationships, feed, videos) hydrate users
// without reading user-infos directly.
type ProfileCard = domain.ProfileCard

type Cards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

type CardInvalidator interface {
	InvalidateCard(accountID string, uid int64)
}

// UserPreferences is the narrow read-only preference view exposed via profiles.preferences@1.
type UserPreferences = domain.UserPreferences

type Preferences interface {
	PreferencesByAccountID(ctx context.Context, accountID string) (UserPreferences, bool, error)
}

// ActiveRegionRecorder is exposed via profiles.ip-region@1 so content and auth leaves
// project a user's recent active province/country region onto their profile.
type ActiveRegionRecorder interface {
	TouchActiveRegion(ctx context.Context, accountID, countryCode, regionName string, nowMillis int64) error
}

type BannerCrop struct {
	FocusX float64
	FocusY float64
	Zoom   float64
}

type FeaturedWorkRef struct {
	Kind     string
	TargetID string
	PinnedAt int64
}

type FeaturedWorkCard struct {
	Kind       string
	TargetID   string
	ShortCode  string
	Title      string
	Summary    string
	CoverURL   string
	AuthorUID  int64
	Visibility string
	Popularity int64
	CreatedAt  int64
	PinnedAt   int64
}

type ExternalLink struct {
	LinkID        string
	Label         string
	URL           string
	VerifyMethod  string
	VerifyToken   string
	Status        string
	VerifiedAt    int64
	LastCheckedAt int64
}

type ExternalLinkInput struct {
	LinkID       string
	Label        string
	URL          string
	VerifyMethod string
}

type IPRegion struct {
	CountryCode string
	RegionName  string
	UpdatedAt   int64
}

type OnlineStatus struct {
	Code  string
	Label string
	Emoji string
}

type Mood struct {
	Text      string
	Emoji     string
	ExpiresAt int64
}

type BadgeInfo struct {
	Tier     string
	Title    string
	Category string
}

type DecorationsInfo struct {
	AvatarFrame   string
	SpaceBg       string
	CommentBubble string
	NicknameColor string
	FanBadge      string
}

type LifecycleInfo struct {
	State                   string
	DeactivationRequestedAt int64
	ScheduledDeletionAt     int64
	MemorializedAt          int64
	MemorialReason          string
	MemorialCommentPolicy   string
}

type RestrictionInfo struct {
	State        string
	MutedUntil   *int64
	BannedUntil  *int64
	Reason       string
	RestrictedAt int64
}

type Visitor struct {
	AccountID string
	UID       int64
	Username  string
	Nickname  string
	Avatar    string
	Signature string
	VisitedAt int64
}

type RecommendedCreator struct {
	AccountID string
	UID       int64
	Username  string
	Nickname  string
	Avatar    string
	Signature string
	Badge     *BadgeInfo
}

type RecommendedTag struct {
	TagID         int64
	DefaultLocale string
	DisplayName   string
}

type OnboardingRecommendations struct {
	OnboardingCompleted   bool
	OnboardingCompletedAt int64
	InterestTagIDs        []int64
	InterestTags          []RecommendedTag
	Creators              []RecommendedCreator
}

type OnboardingResult struct {
	InterestTagIDs        []int64
	OnboardingCompleted   bool
	OnboardingCompletedAt int64
	FollowedCount         int
}

type Profile struct {
	AccountID              string
	UID                    int64
	Email                  string
	Roles                  []string
	Username               string
	Nickname               string
	Avatar                 string
	BannerImage            string
	BannerCrop             *BannerCrop
	Signature              string
	Gender                 string
	Birthday               string
	PendingReview          bool
	CreatedAt              int64
	UpdatedAt              int64
	IsFollowing            bool
	IsSelf                 bool
	FeaturedWorks          []FeaturedWorkCard
	ExternalLinks          []ExternalLink
	IPRegion               *IPRegion
	OnlineStatus           *OnlineStatus
	Mood                   *Mood
	Badge                  *BadgeInfo
	Decorations            *DecorationsInfo
	Lifecycle              *LifecycleInfo
	Restriction            *RestrictionInfo
	DisallowSearchIndexing bool
	DisallowAICrawling     bool
	TimelineRange          string
}

type PrivacySettings struct {
	Favorites                    string
	Following                    string
	Followers                    string
	Likes                        string
	Coins                        string
	History                      string
	LinkedAccounts               string
	Website                      string
	TimelineRange                string
	AllowDirectMessage           string
	AllowMention                 string
	DefaultOriginalImageDownload string
	DefaultWatermarkEnabled      bool
	WatermarkText                string
	DisallowSearchIndexing       bool
	DisallowAICrawling           bool
	InvisibleVisit               bool
	ShowRecentVisitors           string
}

type Settings struct {
	Locale                  string
	Timezone                string
	UnitSystem              string
	ReducedMotion           bool
	ThemeType               string
	ThemeColor              string
	ThemeColorCustom        string
	Wallpaper               string
	ColoredSidebar          bool
	DataSaverMode           bool
	NoSearchRecommendations bool
	NoRelatedVideos         bool
	NoRecentSearch          bool
	NoViewHistory           bool
	OpenInNewWindow         bool
	DevMode                 bool
	SharpAppearanceMode     bool
	FlatAppearanceMode      bool
	ShowCSSDoodle           bool
	Privacy                 PrivacySettings
	ExplicitFields          []string
	InterestTagIDs          []int64
	OnboardingCompletedAt   int64
	UpdatedAt               int64
}

type ProfilePatch struct {
	Username        *string
	Nickname        *string
	Avatar          *string
	BannerImage     *string
	BannerCrop      *BannerCrop
	ClearBannerCrop bool
	Signature       *string
	Gender          *string
	Birthday        *string
	PendingReview   *bool
	EditorID        string
	EditedAt        int64
}

type AdminUsersQuery struct {
	Page        int
	PageSize    int
	SortBy      string
	SortOrder   string
	UID         *int64
	Query       string
	Status      string
	PendingOnly bool
	BlockedOnly bool
}

type Store interface {
	GetMe(ctx context.Context, accountID string) (Profile, Settings, error)
	UpdateProfile(ctx context.Context, accountID string, uid int64, patch ProfilePatch) (Profile, error)
	GetSettings(ctx context.Context, accountID string) (Settings, error)
	UpdateSettings(ctx context.Context, accountID string, uid int64, fields map[string]any, now int64) (Settings, error)
	GetPublicProfile(ctx context.Context, uid int64, viewerAccountID string) (Profile, error)
	AdminListUsers(ctx context.Context, q AdminUsersQuery) ([]Profile, int64, error)
	AdminApproveProfile(ctx context.Context, uid int64, editorID string, now int64) error
	AdminRejectProfile(ctx context.Context, uid int64, editorID string, now int64) error
	AdminClearProfile(ctx context.Context, uid int64, editorID string, now int64) error

	GetOnboardingRecommendations(ctx context.Context, viewerAccountID string) (OnboardingRecommendations, error)
	CompleteOnboarding(ctx context.Context, accountID string, uid int64, interestTagIDs []int64, followUIDs []int64, now int64) (OnboardingResult, error)
	SetPinnedWorks(ctx context.Context, accountID string, uid int64, works []FeaturedWorkRef, now int64) ([]FeaturedWorkCard, error)
	GetExternalLinks(ctx context.Context, accountID string) ([]ExternalLink, error)
	PutExternalLinks(ctx context.Context, accountID string, uid int64, links []ExternalLinkInput, now int64) ([]ExternalLink, error)
	MarkExternalLinkPending(ctx context.Context, accountID, linkID, method string, now int64) (ExternalLink, error)
	UpdateExternalLinkVerification(ctx context.Context, accountID, linkID, method, status string, checkedAt int64) (ExternalLink, error)
	SetOnlineStatus(ctx context.Context, accountID string, uid int64, status OnlineStatus, now int64) (OnlineStatus, error)
	ClearOnlineStatus(ctx context.Context, accountID string, uid int64, now int64) error
	SetMood(ctx context.Context, accountID string, uid int64, mood Mood, now int64) (Mood, error)
	ClearMood(ctx context.Context, accountID string, uid int64, now int64) error
	RecordVisit(ctx context.Context, targetUID int64, viewerAccountID string, viewerUID int64, now int64) error
	ListMyVisitors(ctx context.Context, accountID string, page, pageSize int) ([]Visitor, int64, bool, error)
	DeleteMyVisitor(ctx context.Context, accountID string, visitorUID int64) error
	ClearMyVisitors(ctx context.Context, accountID string) error
	TouchActiveRegion(ctx context.Context, accountID, countryCode, regionName string, nowMillis int64) error
}

// CommentSender and UploaderCheck remain available for comments & videos until Batch 6.
type CommentSender interface {
	CommentSender(context.Context, int64) (map[string]any, error)
}
type UploaderCheck interface {
	HasUploader(context.Context, string) (bool, error)
}
