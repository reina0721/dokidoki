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

func (s Service) GetSettings(ctx context.Context, uuid, token string) profile.Reply {
	if uuid == "" || token == "" {
		return profile.Reply{Message: "获取用户个性设置失败，用户验证时未通过"}
	}
	_, _, err := s.Accounts.ProfileAccount(ctx, identity.Subject{UUID: uuid}, token)
	if err != nil {
		return profile.Reply{Message: "获取用户个性设置失败，用户验证时未通过"}
	}
	row, err := s.Store.Settings(ctx, uuid)
	if err != nil {
		return profile.Reply{Message: "获取用户个性设置失败，查询未成功"}
	}
	return profile.Reply{Success: true, Message: "获取用户设置成功！", UserSettings: row}
}

func (s Service) UpdateSettings(ctx context.Context, uid int64, token string, in profile.Fields) profile.Reply {
	if token == "" {
		return profile.Reply{Message: "更新或创建用户设置失败，非法用户！"}
	}
	uuid, _, err := s.Accounts.ProfileAccount(ctx, identity.Subject{UID: &uid}, token)
	if err != nil {
		return profile.Reply{Message: "更新或创建用户设置失败，非法用户！"}
	}
	patch := profile.Fields{}
	if !fields.StringFields(in, patch, settingsStrings) || !fields.BoolFields(in, patch, settingsBools) || !fields.Array(in, patch, "userPrivaryVisibilitiesSetting") || !fields.Array(in, patch, "userLinkedAccountsVisibilitiesSetting") || len(patch) == 0 {
		return profile.Reply{Message: "更新或创建用户设置失败，必要的数据为空或关联平台信息出错"}
	}
	if !admission.AllowOrigin(ctx, s.Policy, admission.Guarded) {
		return profile.Reply{Message: "更新或创建用户设置失败，非法用户！"}
	}
	patch["editDateTime"] = clock.Now(s.Clock).UnixMilli()
	if err = s.Store.SaveSettings(ctx, uuid, uid, fields.WithIDs(patch)); err != nil {
		return profile.Reply{Message: "更新或创建用户设置失败，没有返回用户设置数据"}
	}
	return profile.Reply{Success: true, Message: "更新或创建用户设置成功", UserSettings: patch}
}
