package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type Source = docconn.Connection

type AccountSummary = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
	CreatedAt int64
}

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

type AccountRestrictions interface {
	ListRestricted(ctx context.Context, state string, page, pageSize int, now int64) ([]RestrictedAccount, int64, error)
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
	Tx           transaction.Transactor
	Clock        clock.Source
	Database     Source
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
	FocusX float64 `bson:"focusX"`
	FocusY float64 `bson:"focusY"`
	Zoom   float64 `bson:"zoom"`
}

type featuredWorkDoc struct {
	Kind     string `bson:"kind"`
	TargetID string `bson:"targetId"`
	PinnedAt int64  `bson:"pinnedAt"`
}

type externalLinkDoc struct {
	LinkID        string `bson:"linkId"`
	Label         string `bson:"label"`
	URL           string `bson:"url"`
	VerifyMethod  string `bson:"verifyMethod,omitempty"`
	VerifyToken   string `bson:"verifyToken,omitempty"`
	Status        string `bson:"status"`
	VerifiedAt    int64  `bson:"verifiedAt,omitempty"`
	LastCheckedAt int64  `bson:"lastCheckedAt,omitempty"`
}

type ipRegionDoc struct {
	CountryCode string `bson:"countryCode,omitempty"`
	RegionName  string `bson:"regionName,omitempty"`
	UpdatedAt   int64  `bson:"updatedAt,omitempty"`
}

type onlineStatusDoc struct {
	Code  string `bson:"code"`
	Label string `bson:"label,omitempty"`
	Emoji string `bson:"emoji,omitempty"`
}

type moodDoc struct {
	Text      string `bson:"text"`
	Emoji     string `bson:"emoji,omitempty"`
	ExpiresAt int64  `bson:"expiresAt"`
}

type profileDoc struct {
	UUID               string            `bson:"UUID"`
	UID                int64             `bson:"uid"`
	Username           string            `bson:"username"`
	UsernameLowerCase  string            `bson:"usernameLowerCase,omitempty"`
	Nickname           string            `bson:"userNickname,omitempty"`
	Avatar             string            `bson:"avatar,omitempty"`
	BannerImage        string            `bson:"userBannerImage,omitempty"`
	BannerCrop         *bannerCropDoc    `bson:"bannerCrop,omitempty"`
	Signature          string            `bson:"signature,omitempty"`
	Gender             string            `bson:"gender,omitempty"`
	Birthday           string            `bson:"userBirthday,omitempty"`
	PendingReview      bool              `bson:"isUpdatedAfterReview,omitempty"`
	FeaturedWorks      []featuredWorkDoc `bson:"featuredWorks,omitempty"`
	ExternalLinks      []externalLinkDoc `bson:"externalLinks,omitempty"`
	LastActiveIPRegion *ipRegionDoc      `bson:"lastActiveIpRegion,omitempty"`
	OnlineStatus       *onlineStatusDoc  `bson:"onlineStatus,omitempty"`
	Mood               *moodDoc          `bson:"mood,omitempty"`
	CreatedAt          int64             `bson:"createDateTime,omitempty"`
	EditedAt           int64             `bson:"editDateTime,omitempty"`
}

type privacyDoc struct {
	Favorites                    string `bson:"favorites,omitempty"`
	Following                    string `bson:"following,omitempty"`
	Followers                    string `bson:"followers,omitempty"`
	Likes                        string `bson:"likes,omitempty"`
	Coins                        string `bson:"coins,omitempty"`
	History                      string `bson:"history,omitempty"`
	LinkedAccounts               string `bson:"linkedAccounts,omitempty"`
	Website                      string `bson:"website,omitempty"`
	TimelineRange                string `bson:"timelineRange,omitempty"`
	AllowDirectMessage           string `bson:"allowDirectMessage,omitempty"`
	AllowMention                 string `bson:"allowMention,omitempty"`
	DefaultOriginalImageDownload string `bson:"defaultOriginalImageDownload,omitempty"`
	DefaultWatermarkEnabled      bool   `bson:"defaultWatermarkEnabled,omitempty"`
	WatermarkText                string `bson:"watermarkText,omitempty"`
	DisallowSearchIndexing       bool   `bson:"disallowSearchIndexing,omitempty"`
	DisallowAICrawling           bool   `bson:"disallowAICrawling,omitempty"`
	InvisibleVisit               bool   `bson:"invisibleVisit,omitempty"`
	ShowRecentVisitors           string `bson:"showRecentVisitors,omitempty"`
}

type settingsDoc struct {
	UUID                    string     `bson:"UUID"`
	UID                     int64      `bson:"uid"`
	Locale                  string     `bson:"locale,omitempty"`
	Timezone                string     `bson:"timezone,omitempty"`
	UnitSystem              string     `bson:"unitSystem,omitempty"`
	ReducedMotion           bool       `bson:"reducedMotion,omitempty"`
	ThemeType               string     `bson:"themeType,omitempty"`
	ThemeColor              string     `bson:"themeColor,omitempty"`
	ThemeColorCustom        string     `bson:"themeColorCustom,omitempty"`
	Wallpaper               string     `bson:"wallpaper,omitempty"`
	ColoredSidebar          bool       `bson:"coloredSidebar,omitempty"`
	DataSaverMode           bool       `bson:"dataSaverMode,omitempty"`
	NoSearchRecommendations bool       `bson:"noSearchRecommendations,omitempty"`
	NoRelatedVideos         bool       `bson:"noRelatedVideos,omitempty"`
	NoRecentSearch          bool       `bson:"noRecentSearch,omitempty"`
	NoViewHistory           bool       `bson:"noViewHistory,omitempty"`
	OpenInNewWindow         bool       `bson:"openInNewWindow,omitempty"`
	DevMode                 bool       `bson:"devMode,omitempty"`
	SharpAppearanceMode     bool       `bson:"sharpAppearanceMode,omitempty"`
	FlatAppearanceMode      bool       `bson:"flatAppearanceMode,omitempty"`
	ShowCSSDoodle           bool       `bson:"showCssDoodle,omitempty"`
	Privacy                 privacyDoc `bson:"privacy,omitempty"`
	InterestTagIDs          []int64    `bson:"interestTagIds,omitempty"`
	OnboardingCompletedAt   int64      `bson:"onboardingCompletedAt,omitempty"`
	EditedAt                int64      `bson:"editDateTime,omitempty"`
}

func (p *Profiles) infos() *mongo.Collection {
	return docconn.Database(p.Database).Collection("user-infos", options.Collection().SetReadPreference(readpref.Primary()))
}

func (p *Profiles) settingsCol() *mongo.Collection {
	return docconn.Database(p.Database).Collection("user-settings", options.Collection().SetReadPreference(readpref.Primary()))
}

func (p *Profiles) visitorsCol() *mongo.Collection {
	return docconn.Database(p.Database).Collection("space-visitors", options.Collection().SetReadPreference(readpref.Primary()))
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
		InterestTagIDs:        interestIDs,
		OnboardingCompletedAt: d.OnboardingCompletedAt,
		UpdatedAt:             d.EditedAt,
	}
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
	err = p.infos().FindOne(ctx, bson.M{"UUID": accountID}).Decode(&info)
	if errors.Is(err, mongo.ErrNoDocuments) {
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
