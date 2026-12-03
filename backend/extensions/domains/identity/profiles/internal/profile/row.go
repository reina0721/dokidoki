package profile

import (
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
)

func RowFields(row api.Row) Fields {
	out := Fields{}
	put := func(k string, v json.Marshaler) {
		if v != nil {
			out[k] = v
		}
	}
	put("_id", row.ID)
	put("uid", row.UID)
	put("uuid", row.UUIDLower)
	put("UUID", row.UUID)
	put("userCreateDateTime", row.UserCreateDateTime)
	put("passwordUpdateDateTime", row.PasswordUpdateDateTime)
	put("roles", row.Roles)
	put("authenticatorType", row.AuthenticatorType)
	put("userDataBootstrapHint", row.UserDataBootstrapHint)
	put("email", row.Email)
	put("username", row.Username)
	put("userNickname", row.UserNickname)
	put("avatar", row.Avatar)
	put("userBannerImage", row.UserBannerImage)
	put("signature", row.Signature)
	put("invitationCode", row.InvitationCode)
	put("gender", row.Gender)
	put("label", row.Label)
	put("userBirthday", row.UserBirthday)
	put("enableCookie", row.EnableCookie)
	put("themeType", row.ThemeType)
	put("themeColor", row.ThemeColor)
	put("themeColorCustom", row.ThemeColorCustom)
	put("wallpaper", row.Wallpaper)
	put("coloredSideBar", row.ColoredSideBar)
	put("dataSaverMode", row.DataSaverMode)
	put("noSearchRecommendations", row.NoSearchRecommendations)
	put("noRelatedVideos", row.NoRelatedVideos)
	put("noRecentSearch", row.NoRecentSearch)
	put("noViewHistory", row.NoViewHistory)
	put("openInNewWindow", row.OpenInNewWindow)
	put("currentLocale", row.CurrentLocale)
	put("timezone", row.Timezone)
	put("unitSystemType", row.UnitSystemType)
	put("devMode", row.DevMode)
	put("sharpAppearanceMode", row.SharpAppearanceMode)
	put("flatAppearanceMode", row.FlatAppearanceMode)
	put("totalCount", row.TotalCount)
	put("isUpdatedAfterReview", row.IsUpdatedAfterReview)
	put("editOperatorUUID", row.EditOperatorUUID)
	put("editDateTime", row.EditDateTime)
	return out
}
