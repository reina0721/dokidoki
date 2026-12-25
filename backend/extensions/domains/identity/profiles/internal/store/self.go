package store

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"slices"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
)

type AccountSummary = domain.AccountSummary

type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
}

type Blocking interface {
	BlockRelations(ctx context.Context, actorUUID, targetUUID string, targetUID int64) (blocked, byOther, hidden bool, err error)
}

type Following interface {
	IsFollowing(ctx context.Context, actorUUID, targetUUID string) (bool, error)
}

type RestrictedAccount = struct {
	AccountID         string
	UID               int64
	Email             string
	Roles             []string
	RestrictionState  string
	MutedUntil        *int64
	BannedUntil       *int64
	RestrictionReason string
	RestrictedAt      *int64
}

type AccountAccessSnapshot = struct {
	AccountID               string
	UID                     int64
	Email                   string
	Roles                   []string
	RestrictionState        string
	MutedUntil              *int64
	BannedUntil             *int64
	RestrictionReason       string
	RestrictedAt            *int64
	LifecycleState          string
	DeactivationRequestedAt *int64
	ScheduledDeletionAt     *int64
	MemorializedAt          *int64
	MemorialReason          string
	MemorialCommentPolicy   string
}

type AccountRestrictions interface {
	ListRestricted(ctx context.Context, state string, page, pageSize int, now int64) ([]RestrictedAccount, int64, error)
	BatchAccountStates(ctx context.Context, accountIDs []string, now int64) (map[string]AccountAccessSnapshot, error)
	ListByLifecycleState(ctx context.Context, lifecycleState string, page, pageSize int) ([]AccountAccessSnapshot, int64, error)
	SearchAccountIDsByEmail(ctx context.Context, query string, limit int) ([]string, error)
}

// Consumer-owned structural type aliases matching optional cross-leaf ports (zero cross-leaf Go imports).

type WorkLookup interface {
	ResolveWork(ctx context.Context, viewerAccountID, kind, id string) (content.WorkSummary, bool, error)
}

type BadgeSummary = struct {
	Tier     string
	Title    string
	Category string
}

type BadgeSummaryReader interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]BadgeSummary, error)
}

type EquippedDecorations = struct {
	AvatarFrame   string
	SpaceBg       string
	CommentBubble string
	NicknameColor string
	FanBadge      string
}

type DecorationsReader interface {
	BatchEquippedByAccountIDs(ctx context.Context, accountIDs []string) (map[string]EquippedDecorations, error)
}

type AccountLifecycle = struct {
	State                 string
	MemorializedAt        int64
	MemorialCommentPolicy string
}

type LifecycleReader interface {
	GetLifecycle(ctx context.Context, accountID string) (AccountLifecycle, bool, error)
}

type BatchFollower interface {
	BatchFollow(ctx context.Context, actorAccountID string, actorUID int64, targetAccountIDs []string) (int, error)
}

type TagCard = struct {
	TagID         int64
	DefaultLocale string
	DisplayName   string
}

type TagCards interface {
	BatchByIDs(ctx context.Context, tagIDs []int64) (map[int64]TagCard, error)
	BatchTermsByIDs(ctx context.Context, tagIDs []int64) (map[int64][]string, error)
}

type Profiles struct {
	References   AssetReferences
	Clock        clock.Source
	Store        datastore.Store
	Accounts     AccountDirectory
	Restrictions AccountRestrictions
	Blocking     Blocking
	Following    Following
	Cards        CardInvalidator
	Works        WorkLookup
	Badges       BadgeSummaryReader
	Decorations  DecorationsReader
	Lifecycle    LifecycleReader
	BatchFollow  BatchFollower
	Tags         TagCards
}

type bannerCropDoc struct {
	FocusX float64 `store:"focusX"`
	FocusY float64 `store:"focusY"`
	Zoom   float64 `store:"zoom"`
}

type featuredWorkDoc struct {
	Kind     string `store:"kind"`
	TargetID string `store:"targetId"`
	PinnedAt int64  `store:"pinnedAt"`
}

type externalLinkDoc struct {
	LinkID        string `store:"linkId"`
	Label         string `store:"label"`
	URL           string `store:"url"`
	VerifyMethod  string `store:"verifyMethod,omitempty"`
	VerifyToken   string `store:"verifyToken,omitempty"`
	Status        string `store:"status"`
	VerifiedAt    int64  `store:"verifiedAt,omitempty"`
	LastCheckedAt int64  `store:"lastCheckedAt,omitempty"`
}

type ipRegionDoc struct {
	CountryCode string `store:"countryCode,omitempty"`
	RegionName  string `store:"regionName,omitempty"`
	UpdatedAt   int64  `store:"updatedAt,omitempty"`
}

type onlineStatusDoc struct {
	Code  string `store:"code"`
	Label string `store:"label,omitempty"`
	Emoji string `store:"emoji,omitempty"`
}

type moodDoc struct {
	Text      string `store:"text"`
	Emoji     string `store:"emoji,omitempty"`
	ExpiresAt int64  `store:"expiresAt"`
}

type profileDoc struct {
	UUID               string            `store:"UUID"`
	UID                int64             `store:"uid"`
	Username           string            `store:"username"`
	UsernameLowerCase  string            `store:"usernameLowerCase,omitempty"`
	Nickname           string            `store:"userNickname,omitempty"`
	Avatar             string            `store:"avatar,omitempty"`
	BannerImage        string            `store:"userBannerImage,omitempty"`
	BannerCrop         *bannerCropDoc    `store:"bannerCrop,omitempty"`
	Signature          string            `store:"signature,omitempty"`
	Gender             string            `store:"gender,omitempty"`
	Birthday           string            `store:"userBirthday,omitempty"`
	PendingReview      bool              `store:"isUpdatedAfterReview,omitempty"`
	FeaturedWorks      []featuredWorkDoc `store:"featuredWorks,omitempty"`
	ExternalLinks      []externalLinkDoc `store:"externalLinks,omitempty"`
	LastActiveIPRegion *ipRegionDoc      `store:"lastActiveIpRegion,omitempty"`
	OnlineStatus       *onlineStatusDoc  `store:"onlineStatus,omitempty"`
	Mood               *moodDoc          `store:"mood,omitempty"`
	CreatedAt          int64             `store:"createDateTime,omitempty"`
	EditedAt           int64             `store:"editDateTime,omitempty"`
}

type privacyDoc struct {
	Favorites                    string `store:"favorites,omitempty"`
	Following                    string `store:"following,omitempty"`
	Followers                    string `store:"followers,omitempty"`
	Likes                        string `store:"likes,omitempty"`
	Coins                        string `store:"coins,omitempty"`
	History                      string `store:"history,omitempty"`
	LinkedAccounts               string `store:"linkedAccounts,omitempty"`
	Website                      string `store:"website,omitempty"`
	TimelineRange                string `store:"timelineRange,omitempty"`
	AllowDirectMessage           string `store:"allowDirectMessage,omitempty"`
	AllowMention                 string `store:"allowMention,omitempty"`
	DefaultOriginalImageDownload string `store:"defaultOriginalImageDownload,omitempty"`
	DefaultWatermarkEnabled      bool   `store:"defaultWatermarkEnabled,omitempty"`
	WatermarkText                string `store:"watermarkText,omitempty"`
	DisallowSearchIndexing       bool   `store:"disallowSearchIndexing,omitempty"`
	DisallowAICrawling           bool   `store:"disallowAICrawling,omitempty"`
	InvisibleVisit               bool   `store:"invisibleVisit,omitempty"`
	ShowRecentVisitors           string `store:"showRecentVisitors,omitempty"`
}

type settingsDoc struct {
	UUID                    string     `store:"UUID"`
	UID                     int64      `store:"uid"`
	Locale                  string     `store:"locale,omitempty"`
	Timezone                string     `store:"timezone,omitempty"`
	UnitSystem              string     `store:"unitSystem,omitempty"`
	ReducedMotion           bool       `store:"reducedMotion,omitempty"`
	ThemeType               string     `store:"themeType,omitempty"`
	ThemeColor              string     `store:"themeColor,omitempty"`
	ThemeColorCustom        string     `store:"themeColorCustom,omitempty"`
	Wallpaper               string     `store:"wallpaper,omitempty"`
	ColoredSidebar          bool       `store:"coloredSidebar,omitempty"`
	DataSaverMode           bool       `store:"dataSaverMode,omitempty"`
	NoSearchRecommendations bool       `store:"noSearchRecommendations,omitempty"`
	NoRelatedVideos         bool       `store:"noRelatedVideos,omitempty"`
	NoRecentSearch          bool       `store:"noRecentSearch,omitempty"`
	NoViewHistory           bool       `store:"noViewHistory,omitempty"`
	OpenInNewWindow         bool       `store:"openInNewWindow,omitempty"`
	DevMode                 bool       `store:"devMode,omitempty"`
	SharpAppearanceMode     bool       `store:"sharpAppearanceMode,omitempty"`
	FlatAppearanceMode      bool       `store:"flatAppearanceMode,omitempty"`
	ShowCSSDoodle           bool       `store:"showCssDoodle,omitempty"`
	Privacy                 privacyDoc `store:"privacy,omitempty"`
	ExplicitFields          []string   `store:"explicitFields,omitempty"`
	InterestTagIDs          []int64    `store:"interestTagIds,omitempty"`
	OnboardingCompletedAt   int64      `store:"onboardingCompletedAt,omitempty"`
	EditedAt                int64      `store:"editDateTime,omitempty"`
}

func (p *Profiles) infos() datastore.Collection {
	return p.Store.Collection("user-infos")
}

func (p *Profiles) settingsCol() datastore.Collection {
	return p.Store.Collection("user-settings")
}

func (p *Profiles) visitorsCol() datastore.Collection {
	return p.Store.Collection("space-visitors")
}

func toAPIExternalLink(d externalLinkDoc) api.ExternalLink {
	return api.ExternalLink{
		LinkID:        d.LinkID,
		Label:         d.Label,
		URL:           d.URL,
		VerifyMethod:  d.VerifyMethod,
		VerifyToken:   d.VerifyToken,
		Status:        d.Status,
		VerifiedAt:    d.VerifiedAt,
		LastCheckedAt: d.LastCheckedAt,
	}
}

func toAPIProfile(d profileDoc, acc *AccountSummary, nowMillis int64) api.Profile {
	out := api.Profile{
		AccountID:     d.UUID,
		UID:           d.UID,
		Username:      d.Username,
		Nickname:      d.Nickname,
		Avatar:        d.Avatar,
		BannerImage:   d.BannerImage,
		Signature:     d.Signature,
		Gender:        d.Gender,
		Birthday:      d.Birthday,
		PendingReview: d.PendingReview,
		CreatedAt:     d.CreatedAt,
		UpdatedAt:     d.EditedAt,
	}
	if d.BannerCrop != nil && d.BannerCrop.Zoom >= 1 {
		out.BannerCrop = &api.BannerCrop{
			FocusX: d.BannerCrop.FocusX,
			FocusY: d.BannerCrop.FocusY,
			Zoom:   d.BannerCrop.Zoom,
		}
	}
	if len(d.ExternalLinks) > 0 {
		out.ExternalLinks = make([]api.ExternalLink, 0, len(d.ExternalLinks))
		for _, l := range d.ExternalLinks {
			out.ExternalLinks = append(out.ExternalLinks, toAPIExternalLink(l))
		}
	}
	if d.LastActiveIPRegion != nil && (d.LastActiveIPRegion.CountryCode != "" || d.LastActiveIPRegion.RegionName != "") {
		out.IPRegion = &api.IPRegion{
			CountryCode: d.LastActiveIPRegion.CountryCode,
			RegionName:  d.LastActiveIPRegion.RegionName,
			UpdatedAt:   d.LastActiveIPRegion.UpdatedAt,
		}
	}
	if d.OnlineStatus != nil && d.OnlineStatus.Code != "" {
		out.OnlineStatus = &api.OnlineStatus{
			Code:  d.OnlineStatus.Code,
			Label: d.OnlineStatus.Label,
			Emoji: d.OnlineStatus.Emoji,
		}
	}
	if d.Mood != nil && d.Mood.Text != "" && (d.Mood.ExpiresAt == 0 || d.Mood.ExpiresAt > nowMillis) {
		out.Mood = &api.Mood{
			Text:      d.Mood.Text,
			Emoji:     d.Mood.Emoji,
			ExpiresAt: d.Mood.ExpiresAt,
		}
	}
	if acc != nil {
		out.Email = acc.Email
		out.Roles = acc.Roles
		if acc.CreatedAt > 0 {
			out.CreatedAt = acc.CreatedAt
		}
	}
	if out.Roles == nil {
		out.Roles = []string{}
	}
	return out
}

func toAPISettings(d settingsDoc) api.Settings {
	locale := d.Locale
	if locale == "" {
		locale = "en"
	}
	tz := d.Timezone
	if tz == "" {
		tz = "UTC"
	}
	unit := d.UnitSystem
	if unit == "" {
		unit = "metric"
	}
	theme := d.ThemeType
	if theme == "" {
		theme = "system"
	}
	ip := defaultInteractionPrivacy(d.Privacy)
	showVisitors := d.Privacy.ShowRecentVisitors
	if showVisitors == "" {
		showVisitors = "public"
	}
	interestIDs := d.InterestTagIDs
	if interestIDs == nil {
		interestIDs = []int64{}
	}
	explicitFields := normalizeExplicitFields(d.ExplicitFields)
	return api.Settings{
		Locale:                  locale,
		Timezone:                tz,
		UnitSystem:              unit,
		ReducedMotion:           d.ReducedMotion,
		ThemeType:               theme,
		ThemeColor:              d.ThemeColor,
		ThemeColorCustom:        d.ThemeColorCustom,
		Wallpaper:               d.Wallpaper,
		ColoredSidebar:          d.ColoredSidebar,
		DataSaverMode:           d.DataSaverMode,
		NoSearchRecommendations: d.NoSearchRecommendations,
		NoRelatedVideos:         d.NoRelatedVideos,
		NoRecentSearch:          d.NoRecentSearch,
		NoViewHistory:           d.NoViewHistory,
		OpenInNewWindow:         d.OpenInNewWindow,
		DevMode:                 d.DevMode,
		SharpAppearanceMode:     d.SharpAppearanceMode,
		FlatAppearanceMode:      d.FlatAppearanceMode,
		ShowCSSDoodle:           d.ShowCSSDoodle,
		Privacy: api.PrivacySettings{
			Favorites:                    d.Privacy.Favorites,
			Following:                    d.Privacy.Following,
			Followers:                    d.Privacy.Followers,
			Likes:                        d.Privacy.Likes,
			Coins:                        d.Privacy.Coins,
			History:                      d.Privacy.History,
			LinkedAccounts:               d.Privacy.LinkedAccounts,
			Website:                      d.Privacy.Website,
			TimelineRange:                ip.TimelineRange,
			AllowDirectMessage:           ip.AllowDirectMessage,
			AllowMention:                 ip.AllowMention,
			DefaultOriginalImageDownload: ip.DefaultOriginalImageDownload,
			DefaultWatermarkEnabled:      ip.DefaultWatermarkEnabled,
			WatermarkText:                ip.WatermarkText,
			DisallowSearchIndexing:       ip.DisallowSearchIndexing,
			DisallowAICrawling:           ip.DisallowAICrawling,
			InvisibleVisit:               d.Privacy.InvisibleVisit,
			ShowRecentVisitors:           showVisitors,
		},
		ExplicitFields:        explicitFields,
		InterestTagIDs:        interestIDs,
		OnboardingCompletedAt: d.OnboardingCompletedAt,
		UpdatedAt:             d.EditedAt,
	}
}

func normalizeExplicitFields(raw []string) []string {
	if len(raw) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, key := range raw {
		if key == "" {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, key)
	}
	slices.Sort(out)
	return out
}

func (p *Profiles) GetMe(ctx context.Context, accountID string) (api.Profile, api.Settings, error) {
	if p.Accounts == nil {
		return api.Profile{}, api.Settings{}, errors.New("account directory unavailable")
	}
	acc, found, err := p.Accounts.ByAccountID(ctx, accountID)
	if err != nil {
		return api.Profile{}, api.Settings{}, err
	}
	if !found {
		return api.Profile{}, api.Settings{}, api.ErrNotFound
	}
	var info profileDoc
	err = p.infos().FindOne(ctx, datastore.Eq("UUID", accountID), datastore.FindOneOptions{}, &info)
	if errors.Is(err, datastore.ErrNotFound) {
		info = profileDoc{UUID: acc.AccountID, UID: acc.UID}
	} else if err != nil {
		return api.Profile{}, api.Settings{}, err
	}
	settings, err := p.GetSettings(ctx, accountID)
	if err != nil {
		return api.Profile{}, api.Settings{}, err
	}
	nowMillis := clock.Now(p.Clock).UnixMilli()
	prof := toAPIProfile(info, &acc, nowMillis)
	prof.IsSelf = true
	prof.DisallowSearchIndexing = settings.Privacy.DisallowSearchIndexing
	prof.DisallowAICrawling = settings.Privacy.DisallowAICrawling
	prof.TimelineRange = settings.Privacy.TimelineRange
	p.hydrateProfileExtras(ctx, &prof, info.FeaturedWorks, accountID)
	return prof, settings, nil
}
