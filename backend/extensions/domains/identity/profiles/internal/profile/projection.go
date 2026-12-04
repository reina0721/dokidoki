package profile

import (
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
)

type invalidField struct{ err error }

func (f invalidField) MarshalJSON() ([]byte, error) { return nil, f.err }
func ProjectValue(row Fields, key string) json.Marshaler {
	val, present := row[key]
	if !present {
		return nil
	}
	raw, err := json.Marshal(val)
	if err != nil {
		return invalidField{err}
	}
	return json.RawMessage(raw)
}
func ProjectRow(row Fields) api.Row {
	return api.Row{
		ID: ProjectValue(row, "_id"), UID: ProjectValue(row, "uid"), UUIDLower: ProjectValue(row, "uuid"), UUID: ProjectValue(row, "UUID"), UserCreateDateTime: ProjectValue(row, "userCreateDateTime"), PasswordUpdateDateTime: ProjectValue(row, "passwordUpdateDateTime"), Roles: ProjectValue(row, "roles"), AuthenticatorType: ProjectValue(row, "authenticatorType"), UserDataBootstrapHint: ProjectValue(row, "userDataBootstrapHint"), Email: ProjectValue(row, "email"), Username: ProjectValue(row, "username"), UserNickname: ProjectValue(row, "userNickname"), Avatar: ProjectValue(row, "avatar"), UserBannerImage: ProjectValue(row, "userBannerImage"), Signature: ProjectValue(row, "signature"), InvitationCode: ProjectValue(row, "invitationCode"), Gender: ProjectValue(row, "gender"), Label: ProjectValue(row, "label"), UserBirthday: ProjectValue(row, "userBirthday"), EnableCookie: ProjectValue(row, "enableCookie"), ThemeType: ProjectValue(row, "themeType"), ThemeColor: ProjectValue(row, "themeColor"), ThemeColorCustom: ProjectValue(row, "themeColorCustom"), Wallpaper: ProjectValue(row, "wallpaper"), ColoredSideBar: ProjectValue(row, "coloredSideBar"), DataSaverMode: ProjectValue(row, "dataSaverMode"), NoSearchRecommendations: ProjectValue(row, "noSearchRecommendations"), NoRelatedVideos: ProjectValue(row, "noRelatedVideos"), NoRecentSearch: ProjectValue(row, "noRecentSearch"), NoViewHistory: ProjectValue(row, "noViewHistory"), OpenInNewWindow: ProjectValue(row, "openInNewWindow"), CurrentLocale: ProjectValue(row, "currentLocale"), Timezone: ProjectValue(row, "timezone"), UnitSystemType: ProjectValue(row, "unitSystemType"), DevMode: ProjectValue(row, "devMode"), SharpAppearanceMode: ProjectValue(row, "sharpAppearanceMode"), FlatAppearanceMode: ProjectValue(row, "flatAppearanceMode"), TotalCount: ProjectValue(row, "totalCount"), IsUpdatedAfterReview: ProjectValue(row, "isUpdatedAfterReview"), EditOperatorUUID: ProjectValue(row, "editOperatorUUID"), EditDateTime: ProjectValue(row, "editDateTime")}
}
