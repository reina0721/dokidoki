package store

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"math"
)

type Composite struct{ Records *Profiles }
type invalidField struct{ err error }

func (f invalidField) MarshalJSON() ([]byte, error) { return nil, f.err }
func projectValue(row profile.Fields, key string) json.Marshaler {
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
func projectedRow(row profile.Fields) api.Row {
	return api.Row{
		ID: projectValue(row, "_id"), UID: projectValue(row, "uid"), UUIDLower: projectValue(row, "uuid"), UUID: projectValue(row, "UUID"), UserCreateDateTime: projectValue(row, "userCreateDateTime"), PasswordUpdateDateTime: projectValue(row, "passwordUpdateDateTime"), Roles: projectValue(row, "roles"), AuthenticatorType: projectValue(row, "authenticatorType"), UserDataBootstrapHint: projectValue(row, "userDataBootstrapHint"), Email: projectValue(row, "email"), Username: projectValue(row, "username"), UserNickname: projectValue(row, "userNickname"), Avatar: projectValue(row, "avatar"), UserBannerImage: projectValue(row, "userBannerImage"), Signature: projectValue(row, "signature"), InvitationCode: projectValue(row, "invitationCode"), Gender: projectValue(row, "gender"), Label: projectValue(row, "label"), UserBirthday: projectValue(row, "userBirthday"), EnableCookie: projectValue(row, "enableCookie"), ThemeType: projectValue(row, "themeType"), ThemeColor: projectValue(row, "themeColor"), ThemeColorCustom: projectValue(row, "themeColorCustom"), Wallpaper: projectValue(row, "wallpaper"), ColoredSideBar: projectValue(row, "coloredSideBar"), DataSaverMode: projectValue(row, "dataSaverMode"), NoSearchRecommendations: projectValue(row, "noSearchRecommendations"), NoRelatedVideos: projectValue(row, "noRelatedVideos"), NoRecentSearch: projectValue(row, "noRecentSearch"), NoViewHistory: projectValue(row, "noViewHistory"), OpenInNewWindow: projectValue(row, "openInNewWindow"), CurrentLocale: projectValue(row, "currentLocale"), Timezone: projectValue(row, "timezone"), UnitSystemType: projectValue(row, "unitSystemType"), DevMode: projectValue(row, "devMode"), SharpAppearanceMode: projectValue(row, "sharpAppearanceMode"), FlatAppearanceMode: projectValue(row, "flatAppearanceMode"), TotalCount: projectValue(row, "totalCount"), IsUpdatedAfterReview: projectValue(row, "isUpdatedAfterReview"), EditOperatorUUID: projectValue(row, "editOperatorUUID"), EditDateTime: projectValue(row, "editDateTime")}
}
func (p Composite) SelfProfile(ctx context.Context, uuid, token string) (api.Row, *int64, string, bool, error) {
	row, err := p.Records.Self(ctx, uuid, token)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Row{}, nil, "", false, nil
	}
	if err != nil {
		return api.Row{}, nil, "", false, err
	}
	var cookie *int64
	switch val := row["uid"].(type) {
	case int64:
		cookie = &val
	case int32:
		n := int64(val)
		cookie = &n
	case float64:
		if math.Trunc(val) == val && math.Abs(val) <= 1<<53-1 {
			n := int64(val)
			cookie = &n
		}
	}
	hint, _ := row["userDataBootstrapHint"].(string)
	return projectedRow(row), cookie, hint, true, nil
}
func (p Composite) BootstrapProfile(ctx context.Context, uid int64, hint string) (api.Row, bool, error) {
	row, err := p.Records.Bootstrap(ctx, uid, hint)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Row{}, false, nil
	}
	if err != nil {
		return api.Row{}, false, err
	}
	return projectedRow(row), true, nil
}
func (p Composite) ReviewPage(ctx context.Context, q api.ReviewQuery) ([]api.Row, int64, error) {
	rows, count, err := p.Records.Reviews(ctx, q)
	if rows == nil || err != nil {
		return nil, count, err
	}
	out := make([]api.Row, len(rows))
	for i, row := range rows {
		out[i] = projectedRow(row)
	}
	return out, count, nil
}
