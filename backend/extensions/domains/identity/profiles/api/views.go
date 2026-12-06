package api

import (
	"context"
	"errors"
)

var (
	ErrNotFound      = errors.New("profile not found")
	ErrUsernameTaken = errors.New("username already taken")
	ErrBlocked       = errors.New("profile blocked")
)

// ProfileCard is the narrow public projection exposed via profiles.cards@1 so sibling
// domains (comments, history, blocking, relationships, feed, videos) hydrate users
// without reading user-infos directly.
type ProfileCard = struct {
	AccountID string
	UID       int64
	Username  string
	Nickname  string
	Avatar    string
	Signature string
	Gender    string
}

type Cards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

type CardInvalidator interface {
	InvalidateCard(accountID string, uid int64)
}

// UserPreferences is the narrow read-only preference view exposed via profiles.preferences@1.
type UserPreferences = struct {
	Locale        string
	Timezone      string
	UnitSystem    string
	ReducedMotion bool
	NoViewHistory bool
}

type Preferences interface {
	PreferencesByAccountID(ctx context.Context, accountID string) (UserPreferences, bool, error)
}

type Profile struct {
	AccountID     string
	UID           int64
	Email         string
	Roles         []string
	Username      string
	Nickname      string
	Avatar        string
	BannerImage   string
	Signature     string
	Gender        string
	Birthday      string
	PendingReview bool
	CreatedAt     int64
	UpdatedAt     int64
	IsFollowing   bool
	IsSelf        bool
}

type PrivacySettings struct {
	Favorites      string
	Following      string
	Followers      string
	History        string
	LinkedAccounts string
	Website        string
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
	UpdatedAt               int64
}

type ProfilePatch struct {
	Username      *string
	Nickname      *string
	Avatar        *string
	BannerImage   *string
	Signature     *string
	Gender        *string
	Birthday      *string
	PendingReview *bool
	EditorID      string
	EditedAt      int64
}

type AdminUsersQuery struct {
	Page        int
	PageSize    int
	SortBy      string
	SortOrder   string
	UID         *int64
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
	AdminClearProfile(ctx context.Context, uid int64, editorID string, now int64) error
}

// CommentSender and UploaderCheck remain available for comments & videos until Batch 6.
type CommentSender interface {
	CommentSender(context.Context, int64) (map[string]any, error)
}
type UploaderCheck interface {
	HasUploader(context.Context, string) (bool, error)
}
