package settings

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/fields"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
)

type Store interface {
	Settings(context.Context, string) (profile.Fields, error)
	SaveSettings(context.Context, string, int64, profile.Fields) error
}
type Service struct {
	Clock    clock.Source
	Policy   admission.Policy
	Store    Store
	Accounts identity.Accounts
}

var settingsStrings = strings.Fields("themeType themeColor themeColorCustom wallpaper dataSaverMode currentLocale timezone unitSystemType userWebsitePrivacySetting")
var settingsBools = strings.Fields("enableCookie coloredSideBar noSearchRecommendations noRelatedVideos noRecentSearch noViewHistory openInNewWindow devMode showCssDoodle sharpAppearanceMode flatAppearanceMode")

func (s Service) GetSettings(ctx context.Context, uuid, token string) profile.Outcome {
	if uuid == "" || token == "" {
		return profile.Outcome{Code: profile.MissingSettingsSession}
	}
	_, _, err := s.Accounts.ProfileAccount(ctx, identity.Subject{UUID: uuid}, token)
	if err != nil {
		return profile.Outcome{Cause: err, Code: profile.SettingsSessionDenied}
	}
	row, err := s.Store.Settings(ctx, uuid)
	if err != nil {
		return profile.Outcome{Cause: err, Code: profile.SettingsReadFailed}
	}
	return profile.Outcome{Code: profile.SettingsRead, Document: row}
}

func (s Service) UpdateSettings(ctx context.Context, uid int64, token string, in profile.Fields) profile.Outcome {
	if token == "" {
		return profile.Outcome{Code: profile.MissingSettingsWriter}
	}
	uuid, _, err := s.Accounts.ProfileAccount(ctx, identity.Subject{UID: &uid}, token)
	if err != nil {
		return profile.Outcome{Cause: err, Code: profile.SettingsWriterDenied}
	}
	patch := profile.Fields{}
	if !fields.StringFields(in, patch, settingsStrings) || !fields.BoolFields(in, patch, settingsBools) || !fields.Array(in, patch, "userPrivaryVisibilitiesSetting") || !fields.Array(in, patch, "userLinkedAccountsVisibilitiesSetting") || len(patch) == 0 {
		return profile.Outcome{Code: profile.InvalidSettings}
	}
	if !admission.AllowOrigin(ctx, s.Policy, admission.Guarded) {
		return profile.Outcome{Code: profile.SettingsOriginDenied}
	}
	patch["editDateTime"] = clock.Now(s.Clock).UnixMilli()
	if err = s.Store.SaveSettings(ctx, uuid, uid, fields.WithIDs(patch)); err != nil {
		return profile.Outcome{Cause: err, Code: profile.SettingsWriteFailed}
	}
	return profile.Outcome{Code: profile.SettingsUpdated, Document: patch}
}
