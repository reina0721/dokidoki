package httpapi

import (
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
)

type UpdateProfileRequest struct {
	Username    transport.Optional[string] `json:"username"`
	Nickname    transport.Optional[string] `json:"nickname"`
	Avatar      transport.Optional[string] `json:"avatar"`
	BannerImage transport.Optional[string] `json:"bannerImage"`
	Signature   transport.Optional[string] `json:"signature"`
	Gender      transport.Optional[string] `json:"gender"`
	Birthday    transport.Optional[string] `json:"birthday"`
}

type PrivacyData struct {
	Favorites      string `json:"favorites,omitempty"`
	Following      string `json:"following,omitempty"`
	Followers      string `json:"followers,omitempty"`
	History        string `json:"history,omitempty"`
	LinkedAccounts string `json:"linkedAccounts,omitempty"`
	Website        string `json:"website,omitempty"`
}

type UpdateSettingsRequest struct {
	Locale                  transport.Optional[string]      `json:"locale"`
	Timezone                transport.Optional[string]      `json:"timezone"`
	UnitSystem              transport.Optional[string]      `json:"unitSystem"`
	ReducedMotion           transport.Optional[bool]        `json:"reducedMotion"`
	ThemeType               transport.Optional[string]      `json:"themeType"`
	ThemeColor              transport.Optional[string]      `json:"themeColor"`
	ThemeColorCustom        transport.Optional[string]      `json:"themeColorCustom"`
	Wallpaper               transport.Optional[string]      `json:"wallpaper"`
	ColoredSidebar          transport.Optional[bool]        `json:"coloredSidebar"`
	DataSaverMode           transport.Optional[bool]        `json:"dataSaverMode"`
	NoSearchRecommendations transport.Optional[bool]        `json:"noSearchRecommendations"`
	NoRelatedVideos         transport.Optional[bool]        `json:"noRelatedVideos"`
	NoRecentSearch          transport.Optional[bool]        `json:"noRecentSearch"`
	NoViewHistory           transport.Optional[bool]        `json:"noViewHistory"`
	OpenInNewWindow         transport.Optional[bool]        `json:"openInNewWindow"`
	DevMode                 transport.Optional[bool]        `json:"devMode"`
	SharpAppearanceMode     transport.Optional[bool]        `json:"sharpAppearanceMode"`
	FlatAppearanceMode      transport.Optional[bool]        `json:"flatAppearanceMode"`
	ShowCSSDoodle           transport.Optional[bool]        `json:"showCssDoodle"`
	Privacy                 transport.Optional[PrivacyData] `json:"privacy"`
}

type ProfileData struct {
	AccountID     string   `json:"accountId"`
	UID           int64    `json:"uid"`
	Email         string   `json:"email,omitempty"`
	Roles         []string `json:"roles,omitempty"`
	Username      string   `json:"username"`
	Nickname      string   `json:"nickname,omitempty"`
	Avatar        string   `json:"avatar,omitempty"`
	BannerImage   string   `json:"bannerImage,omitempty"`
	Signature     string   `json:"signature,omitempty"`
	Gender        string   `json:"gender,omitempty"`
	Birthday      string   `json:"birthday,omitempty"`
	PendingReview bool     `json:"pendingReview,omitempty"`
	IsFollowing   bool     `json:"isFollowing,omitempty"`
	IsSelf        bool     `json:"isSelf,omitempty"`
	CreatedAt     string   `json:"createdAt,omitempty"`
	UpdatedAt     string   `json:"updatedAt,omitempty"`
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
	UpdatedAt               string      `json:"updatedAt,omitempty"`
}

type UsernameAvailabilityData struct {
	Username  string `json:"username"`
	Available bool   `json:"available"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

func toProfileData(p api.Profile) ProfileData {
	return ProfileData{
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
		CreatedAt:     formatMillis(p.CreatedAt),
		UpdatedAt:     formatMillis(p.UpdatedAt),
	}
}

func toSettingsData(s api.Settings) SettingsData {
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
			Favorites:      s.Privacy.Favorites,
			Following:      s.Privacy.Following,
			Followers:      s.Privacy.Followers,
			History:        s.Privacy.History,
			LinkedAccounts: s.Privacy.LinkedAccounts,
			Website:        s.Privacy.Website,
		},
		UpdatedAt: formatMillis(s.UpdatedAt),
	}
}
