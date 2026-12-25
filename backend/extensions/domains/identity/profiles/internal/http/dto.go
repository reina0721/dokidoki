package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/extlink"
)

type BannerCropData struct {
	FocusX float64 `json:"focusX"`
	FocusY float64 `json:"focusY"`
	Zoom   float64 `json:"zoom"`
}

type AvatarUploadGrantData struct {
	UploadURL string `json:"uploadUrl"`
	AssetKey  string `json:"assetKey"`
}

type UpdateProfileRequest struct {
	Username    transport.Optional[string]         `json:"username"`
	Nickname    transport.Optional[string]         `json:"nickname"`
	Avatar      transport.Optional[string]         `json:"avatar"`
	BannerImage transport.Optional[string]         `json:"bannerImage"`
	BannerCrop  transport.Optional[BannerCropData] `json:"bannerCrop"`
	Signature   transport.Optional[string]         `json:"signature"`
	Gender      transport.Optional[string]         `json:"gender"`
	Birthday    transport.Optional[string]         `json:"birthday"`
}

type PrivacyPatchRequest struct {
	Favorites                    transport.Optional[string] `json:"favorites"`
	Following                    transport.Optional[string] `json:"following"`
	Followers                    transport.Optional[string] `json:"followers"`
	Likes                        transport.Optional[string] `json:"likes"`
	Coins                        transport.Optional[string] `json:"coins"`
	History                      transport.Optional[string] `json:"history"`
	LinkedAccounts               transport.Optional[string] `json:"linkedAccounts"`
	Website                      transport.Optional[string] `json:"website"`
	TimelineRange                transport.Optional[string] `json:"timelineRange"`
	AllowDirectMessage           transport.Optional[string] `json:"allowDirectMessage"`
	AllowMention                 transport.Optional[string] `json:"allowMention"`
	DefaultOriginalImageDownload transport.Optional[string] `json:"defaultOriginalImageDownload"`
	DefaultWatermarkEnabled      transport.Optional[bool]   `json:"defaultWatermarkEnabled"`
	WatermarkText                transport.Optional[string] `json:"watermarkText"`
	DisallowSearchIndexing       transport.Optional[bool]   `json:"disallowSearchIndexing"`
	DisallowAICrawling           transport.Optional[bool]   `json:"disallowAICrawling"`
	InvisibleVisit               transport.Optional[bool]   `json:"invisibleVisit"`
	ShowRecentVisitors           transport.Optional[string] `json:"showRecentVisitors"`
}

type PrivacyData struct {
	Favorites                    string `json:"favorites,omitempty"`
	Following                    string `json:"following,omitempty"`
	Followers                    string `json:"followers,omitempty"`
	Likes                        string `json:"likes,omitempty"`
	Coins                        string `json:"coins,omitempty"`
	History                      string `json:"history,omitempty"`
	LinkedAccounts               string `json:"linkedAccounts,omitempty"`
	Website                      string `json:"website,omitempty"`
	TimelineRange                string `json:"timelineRange,omitempty"`
	AllowDirectMessage           string `json:"allowDirectMessage,omitempty"`
	AllowMention                 string `json:"allowMention,omitempty"`
	DefaultOriginalImageDownload string `json:"defaultOriginalImageDownload,omitempty"`
	DefaultWatermarkEnabled      bool   `json:"defaultWatermarkEnabled"`
	WatermarkText                string `json:"watermarkText,omitempty"`
	DisallowSearchIndexing       bool   `json:"disallowSearchIndexing"`
	DisallowAICrawling           bool   `json:"disallowAICrawling"`
	InvisibleVisit               bool   `json:"invisibleVisit"`
	ShowRecentVisitors           string `json:"showRecentVisitors,omitempty"`
}

type UpdateSettingsRequest struct {
	Locale                  transport.Optional[string]              `json:"locale"`
	Timezone                transport.Optional[string]              `json:"timezone"`
	UnitSystem              transport.Optional[string]              `json:"unitSystem"`
	ReducedMotion           transport.Optional[bool]                `json:"reducedMotion"`
	ThemeType               transport.Optional[string]              `json:"themeType"`
	ThemeColor              transport.Optional[string]              `json:"themeColor"`
	ThemeColorCustom        transport.Optional[string]              `json:"themeColorCustom"`
	Wallpaper               transport.Optional[string]              `json:"wallpaper"`
	ColoredSidebar          transport.Optional[bool]                `json:"coloredSidebar"`
	DataSaverMode           transport.Optional[bool]                `json:"dataSaverMode"`
	NoSearchRecommendations transport.Optional[bool]                `json:"noSearchRecommendations"`
	NoRelatedVideos         transport.Optional[bool]                `json:"noRelatedVideos"`
	NoRecentSearch          transport.Optional[bool]                `json:"noRecentSearch"`
	NoViewHistory           transport.Optional[bool]                `json:"noViewHistory"`
	OpenInNewWindow         transport.Optional[bool]                `json:"openInNewWindow"`
	DevMode                 transport.Optional[bool]                `json:"devMode"`
	SharpAppearanceMode     transport.Optional[bool]                `json:"sharpAppearanceMode"`
	FlatAppearanceMode      transport.Optional[bool]                `json:"flatAppearanceMode"`
	ShowCSSDoodle           transport.Optional[bool]                `json:"showCssDoodle"`
	Privacy                 transport.Optional[PrivacyPatchRequest] `json:"privacy"`
}

type FeaturedWorkData struct {
	Kind       string `json:"kind"`
	TargetID   string `json:"targetId"`
	ShortCode  string `json:"shortCode,omitempty"`
	Title      string `json:"title,omitempty"`
	Summary    string `json:"summary,omitempty"`
	CoverURL   string `json:"coverUrl,omitempty"`
	AuthorUID  int64  `json:"authorUid,omitempty"`
	Visibility string `json:"visibility,omitempty"`
	Popularity int64  `json:"popularity,omitempty"`
	CreatedAt  string `json:"createdAt,omitempty"`
	PinnedAt   string `json:"pinnedAt,omitempty"`
}

type ExternalLinkPublicData struct {
	LinkID     string `json:"linkId"`
	Label      string `json:"label"`
	URL        string `json:"url"`
	Status     string `json:"status"`
	VerifiedAt string `json:"verifiedAt,omitempty"`
}

type ExternalLinkOwnerData struct {
	LinkID         string `json:"linkId"`
	Label          string `json:"label"`
	URL            string `json:"url"`
	VerifyMethod   string `json:"verifyMethod,omitempty"`
	VerifyToken    string `json:"verifyToken,omitempty"`
	DNSRecordHost  string `json:"dnsRecordHost,omitempty"`
	DNSRecordValue string `json:"dnsRecordValue,omitempty"`
	Status         string `json:"status"`
	VerifiedAt     string `json:"verifiedAt,omitempty"`
	LastCheckedAt  string `json:"lastCheckedAt,omitempty"`
}

type IPRegionData struct {
	CountryCode string `json:"countryCode,omitempty"`
	RegionName  string `json:"regionName,omitempty"`
	Display     string `json:"display,omitempty"`
	UpdatedAt   string `json:"updatedAt,omitempty"`
}

type OnlineStatusData struct {
	Code  string `json:"code"`
	Label string `json:"label,omitempty"`
	Emoji string `json:"emoji,omitempty"`
}

type MoodData struct {
	Text      string `json:"text"`
	Emoji     string `json:"emoji,omitempty"`
	ExpiresAt string `json:"expiresAt,omitempty"`
}

type BadgeData struct {
	Tier     string `json:"tier,omitempty"`
	Title    string `json:"title,omitempty"`
	Category string `json:"category,omitempty"`
}

type DecorationsData struct {
	AvatarFrame   string `json:"avatarFrame,omitempty"`
	SpaceBg       string `json:"spaceBg,omitempty"`
	CommentBubble string `json:"commentBubble,omitempty"`
	NicknameColor string `json:"nicknameColor,omitempty"`
	FanBadge      string `json:"fanBadge,omitempty"`
}

type LifecycleData struct {
	State                   string `json:"state"`
	DeactivationRequestedAt string `json:"deactivationRequestedAt,omitempty"`
	ScheduledDeletionAt     string `json:"scheduledDeletionAt,omitempty"`
	MemorializedAt          string `json:"memorializedAt,omitempty"`
	MemorialReason          string `json:"memorialReason,omitempty"`
	MemorialCommentPolicy   string `json:"memorialCommentPolicy,omitempty"`
}

type RestrictionData struct {
	State        string `json:"state"`
	MutedUntil   string `json:"mutedUntil,omitempty"`
	BannedUntil  string `json:"bannedUntil,omitempty"`
	Reason       string `json:"reason,omitempty"`
	RestrictedAt string `json:"restrictedAt,omitempty"`
}

type AdminProfileModerationRequest struct {
	Reason string `json:"reason,omitempty"`
}

type ProfileData struct {
	AccountID     string                   `json:"accountId"`
	UID           int64                    `json:"uid"`
	Email         string                   `json:"email,omitempty"`
	Roles         []string                 `json:"roles,omitempty"`
	Username      string                   `json:"username"`
	Nickname      string                   `json:"nickname,omitempty"`
	Avatar        string                   `json:"avatar,omitempty"`
	BannerImage   string                   `json:"bannerImage,omitempty"`
	BannerCrop    *BannerCropData          `json:"bannerCrop,omitempty"`
	Signature     string                   `json:"signature,omitempty"`
	Gender        string                   `json:"gender,omitempty"`
	Birthday      string                   `json:"birthday,omitempty"`
	PendingReview bool                     `json:"pendingReview,omitempty"`
	IsFollowing   bool                     `json:"isFollowing,omitempty"`
	IsSelf        bool                     `json:"isSelf,omitempty"`
	FeaturedWorks []FeaturedWorkData       `json:"featuredWorks,omitempty"`
	ExternalLinks []ExternalLinkPublicData `json:"externalLinks,omitempty"`
	IPRegion      *IPRegionData            `json:"ipRegion,omitempty"`
	OnlineStatus  *OnlineStatusData        `json:"onlineStatus,omitempty"`
	Mood          *MoodData                `json:"mood,omitempty"`
	Badge         *BadgeData               `json:"badge,omitempty"`
	Decorations   *DecorationsData         `json:"decorations,omitempty"`
	Lifecycle     *LifecycleData           `json:"lifecycle,omitempty"`
	Restriction   *RestrictionData         `json:"restriction,omitempty"`
	TimelineRange string                   `json:"timelineRange,omitempty"`
	CreatedAt     string                   `json:"createdAt,omitempty"`
	UpdatedAt     string                   `json:"updatedAt,omitempty"`
}

type MeData struct {
	Profile  ProfileData  `json:"profile"`
	Settings SettingsData `json:"settings"`
}

type SettingsData struct {
	Locale                  string      `json:"locale"`
	Timezone                string      `json:"timezone"`
	UnitSystem              string      `json:"unitSystem"`
	ReducedMotion           bool        `json:"reducedMotion"`
	ThemeType               string      `json:"themeType"`
	ThemeColor              string      `json:"themeColor,omitempty"`
	ThemeColorCustom        string      `json:"themeColorCustom,omitempty"`
	Wallpaper               string      `json:"wallpaper,omitempty"`
	ColoredSidebar          bool        `json:"coloredSidebar"`
	DataSaverMode           bool        `json:"dataSaverMode"`
	NoSearchRecommendations bool        `json:"noSearchRecommendations"`
	NoRelatedVideos         bool        `json:"noRelatedVideos"`
	NoRecentSearch          bool        `json:"noRecentSearch"`
	NoViewHistory           bool        `json:"noViewHistory"`
	OpenInNewWindow         bool        `json:"openInNewWindow"`
	DevMode                 bool        `json:"devMode"`
	SharpAppearanceMode     bool        `json:"sharpAppearanceMode"`
	FlatAppearanceMode      bool        `json:"flatAppearanceMode"`
	ShowCSSDoodle           bool        `json:"showCssDoodle"`
	Privacy                 PrivacyData `json:"privacy"`
	ExplicitFields          []string    `json:"explicitFields"`
	InterestTagIDs          []int64     `json:"interestTagIds"`
	OnboardingCompleted     bool        `json:"onboardingCompleted"`
	OnboardingCompletedAt   string      `json:"onboardingCompletedAt,omitempty"`
	UpdatedAt               string      `json:"updatedAt,omitempty"`
}

type UsernameAvailabilityData struct {
	Username  string `json:"username"`
	Available bool   `json:"available"`
}

type BannerUploadGrantData struct {
	AssetKey  string            `json:"assetKey"`
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	ExpiresAt string            `json:"expiresAt"`
}

type RecommendedCreatorData struct {
	AccountID string     `json:"accountId"`
	UID       int64      `json:"uid"`
	Username  string     `json:"username"`
	Nickname  string     `json:"nickname,omitempty"`
	Avatar    string     `json:"avatar,omitempty"`
	Signature string     `json:"signature,omitempty"`
	Badge     *BadgeData `json:"badge,omitempty"`
}

type RecommendedTagData struct {
	TagID         int64  `json:"tagId"`
	DefaultLocale string `json:"defaultLocale,omitempty"`
	DisplayName   string `json:"displayName"`
}

type OnboardingRecommendationsData struct {
	OnboardingCompleted   bool                     `json:"onboardingCompleted"`
	OnboardingCompletedAt string                   `json:"onboardingCompletedAt,omitempty"`
	InterestTagIDs        []int64                  `json:"interestTagIds"`
	InterestTags          []RecommendedTagData     `json:"interestTags"`
	Creators              []RecommendedCreatorData `json:"creators"`
}

type CompleteOnboardingRequest struct {
	InterestTagIDs []int64 `json:"interestTagIds"`
	FollowUIDs     []int64 `json:"followUids"`
}

type OnboardingResultData struct {
	InterestTagIDs        []int64 `json:"interestTagIds"`
	OnboardingCompleted   bool    `json:"onboardingCompleted"`
	OnboardingCompletedAt string  `json:"onboardingCompletedAt,omitempty"`
	FollowedCount         int     `json:"followedCount"`
}

type PinnedWorkInput struct {
	Kind     string `json:"kind"`
	TargetID string `json:"targetId"`
}

type UpdatePinnedWorksRequest struct {
	Works []PinnedWorkInput `json:"works"`
}

type ExternalLinkInputRequest struct {
	LinkID       string `json:"linkId,omitempty"`
	Label        string `json:"label"`
	URL          string `json:"url"`
	VerifyMethod string `json:"verifyMethod,omitempty"`
}

type UpdateExternalLinksRequest struct {
	Links []ExternalLinkInputRequest `json:"links"`
}

type VerifyExternalLinkRequest struct {
	VerifyMethod string `json:"verifyMethod,omitempty"`
}

type VerifyExternalLinkResponse struct {
	Link   ExternalLinkOwnerData `json:"link"`
	Queued bool                  `json:"queued"`
	JobID  string                `json:"jobId,omitempty"`
}

type UpdateStatusRequest struct {
	Code  string `json:"code"`
	Label string `json:"label,omitempty"`
	Emoji string `json:"emoji,omitempty"`
}

type UpdateMoodRequest struct {
	Text     string `json:"text"`
	Emoji    string `json:"emoji,omitempty"`
	TTLHours int    `json:"ttlHours,omitempty"`
}

type VisitorData struct {
	AccountID string `json:"accountId"`
	UID       int64  `json:"uid"`
	Username  string `json:"username,omitempty"`
	Nickname  string `json:"nickname,omitempty"`
	Avatar    string `json:"avatar,omitempty"`
	Signature string `json:"signature,omitempty"`
	VisitedAt string `json:"visitedAt,omitempty"`
}

type VisitorsListData struct {
	Items          []VisitorData `json:"items"`
	InvisibleVisit bool          `json:"invisibleVisit"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toFeaturedWorkData(w api.FeaturedWorkCard) FeaturedWorkData {
	return FeaturedWorkData{
		Kind:       w.Kind,
		TargetID:   w.TargetID,
		ShortCode:  w.ShortCode,
		Title:      w.Title,
		Summary:    w.Summary,
		CoverURL:   w.CoverURL,
		AuthorUID:  w.AuthorUID,
		Visibility: w.Visibility,
		Popularity: w.Popularity,
		CreatedAt:  formatMillis(w.CreatedAt),
		PinnedAt:   formatMillis(w.PinnedAt),
	}
}

func toExternalLinkOwnerData(l api.ExternalLink) ExternalLinkOwnerData {
	return ExternalLinkOwnerData{
		LinkID:         l.LinkID,
		Label:          l.Label,
		URL:            l.URL,
		VerifyMethod:   l.VerifyMethod,
		VerifyToken:    l.VerifyToken,
		DNSRecordHost:  extlink.DNSRecordHost(l.URL),
		DNSRecordValue: extlink.DNSRecordValue(l.VerifyToken),
		Status:         l.Status,
		VerifiedAt:     formatMillis(l.VerifiedAt),
		LastCheckedAt:  formatMillis(l.LastCheckedAt),
	}
}

func toProfileData(p api.Profile) ProfileData {
	out := ProfileData{
		AccountID:     p.AccountID,
		UID:           p.UID,
		Email:         p.Email,
		Roles:         p.Roles,
		Username:      p.Username,
		Nickname:      p.Nickname,
		Avatar:        p.Avatar,
		BannerImage:   p.BannerImage,
		Signature:     p.Signature,
		Gender:        p.Gender,
		Birthday:      p.Birthday,
		PendingReview: p.PendingReview,
		IsFollowing:   p.IsFollowing,
		IsSelf:        p.IsSelf,
		TimelineRange: p.TimelineRange,
		CreatedAt:     formatMillis(p.CreatedAt),
		UpdatedAt:     formatMillis(p.UpdatedAt),
	}
	if p.BannerCrop != nil {
		out.BannerCrop = &BannerCropData{
			FocusX: p.BannerCrop.FocusX,
			FocusY: p.BannerCrop.FocusY,
			Zoom:   p.BannerCrop.Zoom,
		}
	}
	if len(p.FeaturedWorks) > 0 {
		out.FeaturedWorks = make([]FeaturedWorkData, 0, len(p.FeaturedWorks))
		for _, w := range p.FeaturedWorks {
			out.FeaturedWorks = append(out.FeaturedWorks, toFeaturedWorkData(w))
		}
	}
	if len(p.ExternalLinks) > 0 {
		out.ExternalLinks = make([]ExternalLinkPublicData, 0, len(p.ExternalLinks))
		for _, l := range p.ExternalLinks {
			out.ExternalLinks = append(out.ExternalLinks, ExternalLinkPublicData{
				LinkID:     l.LinkID,
				Label:      l.Label,
				URL:        l.URL,
				Status:     l.Status,
				VerifiedAt: formatMillis(l.VerifiedAt),
			})
		}
	}
	if p.IPRegion != nil {
		display := p.IPRegion.RegionName
		if display == "" {
			display = p.IPRegion.CountryCode
		}
		out.IPRegion = &IPRegionData{
			CountryCode: p.IPRegion.CountryCode,
			RegionName:  p.IPRegion.RegionName,
			Display:     display,
			UpdatedAt:   formatMillis(p.IPRegion.UpdatedAt),
		}
	}
	if p.OnlineStatus != nil {
		out.OnlineStatus = &OnlineStatusData{
			Code:  p.OnlineStatus.Code,
			Label: p.OnlineStatus.Label,
			Emoji: p.OnlineStatus.Emoji,
		}
	}
	if p.Mood != nil {
		out.Mood = &MoodData{
			Text:      p.Mood.Text,
			Emoji:     p.Mood.Emoji,
			ExpiresAt: formatMillis(p.Mood.ExpiresAt),
		}
	}
	if p.Badge != nil {
		out.Badge = &BadgeData{
			Tier:     p.Badge.Tier,
			Title:    p.Badge.Title,
			Category: p.Badge.Category,
		}
	}
	if p.Decorations != nil {
		out.Decorations = &DecorationsData{
			AvatarFrame:   p.Decorations.AvatarFrame,
			SpaceBg:       p.Decorations.SpaceBg,
			CommentBubble: p.Decorations.CommentBubble,
			NicknameColor: p.Decorations.NicknameColor,
			FanBadge:      p.Decorations.FanBadge,
		}
	}
	if p.Lifecycle != nil {
		out.Lifecycle = &LifecycleData{
			State:                   p.Lifecycle.State,
			DeactivationRequestedAt: formatMillis(p.Lifecycle.DeactivationRequestedAt),
			ScheduledDeletionAt:     formatMillis(p.Lifecycle.ScheduledDeletionAt),
			MemorializedAt:          formatMillis(p.Lifecycle.MemorializedAt),
			MemorialReason:          p.Lifecycle.MemorialReason,
			MemorialCommentPolicy:   p.Lifecycle.MemorialCommentPolicy,
		}
	}
	if p.Restriction != nil {
		rd := &RestrictionData{
			State:        p.Restriction.State,
			Reason:       p.Restriction.Reason,
			RestrictedAt: formatMillis(p.Restriction.RestrictedAt),
		}
		if p.Restriction.MutedUntil != nil && *p.Restriction.MutedUntil > 0 {
			rd.MutedUntil = formatMillis(*p.Restriction.MutedUntil)
		}
		if p.Restriction.BannedUntil != nil && *p.Restriction.BannedUntil > 0 {
			rd.BannedUntil = formatMillis(*p.Restriction.BannedUntil)
		}
		out.Restriction = rd
	}
	return out
}

func toSettingsData(s api.Settings) SettingsData {
	interestIDs := s.InterestTagIDs
	if interestIDs == nil {
		interestIDs = []int64{}
	}
	explicitFields := s.ExplicitFields
	if explicitFields == nil {
		explicitFields = []string{}
	}
	return SettingsData{
		Locale:                  s.Locale,
		Timezone:                s.Timezone,
		UnitSystem:              s.UnitSystem,
		ReducedMotion:           s.ReducedMotion,
		ThemeType:               s.ThemeType,
		ThemeColor:              s.ThemeColor,
		ThemeColorCustom:        s.ThemeColorCustom,
		Wallpaper:               s.Wallpaper,
		ColoredSidebar:          s.ColoredSidebar,
		DataSaverMode:           s.DataSaverMode,
		NoSearchRecommendations: s.NoSearchRecommendations,
		NoRelatedVideos:         s.NoRelatedVideos,
		NoRecentSearch:          s.NoRecentSearch,
		NoViewHistory:           s.NoViewHistory,
		OpenInNewWindow:         s.OpenInNewWindow,
		DevMode:                 s.DevMode,
		SharpAppearanceMode:     s.SharpAppearanceMode,
		FlatAppearanceMode:      s.FlatAppearanceMode,
		ShowCSSDoodle:           s.ShowCSSDoodle,
		Privacy: PrivacyData{
			Favorites:                    s.Privacy.Favorites,
			Following:                    s.Privacy.Following,
			Followers:                    s.Privacy.Followers,
			Likes:                        s.Privacy.Likes,
			Coins:                        s.Privacy.Coins,
			History:                      s.Privacy.History,
			LinkedAccounts:               s.Privacy.LinkedAccounts,
			Website:                      s.Privacy.Website,
			TimelineRange:                s.Privacy.TimelineRange,
			AllowDirectMessage:           s.Privacy.AllowDirectMessage,
			AllowMention:                 s.Privacy.AllowMention,
			DefaultOriginalImageDownload: s.Privacy.DefaultOriginalImageDownload,
			DefaultWatermarkEnabled:      s.Privacy.DefaultWatermarkEnabled,
			WatermarkText:                s.Privacy.WatermarkText,
			DisallowSearchIndexing:       s.Privacy.DisallowSearchIndexing,
			DisallowAICrawling:           s.Privacy.DisallowAICrawling,
			InvisibleVisit:               s.Privacy.InvisibleVisit,
			ShowRecentVisitors:           s.Privacy.ShowRecentVisitors,
		},
		ExplicitFields:        explicitFields,
		InterestTagIDs:        interestIDs,
		OnboardingCompleted:   s.OnboardingCompletedAt > 0,
		OnboardingCompletedAt: formatMillis(s.OnboardingCompletedAt),
		UpdatedAt:             formatMillis(s.UpdatedAt),
	}
}
