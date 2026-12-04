package api

import (
	"context"
	"encoding/json"
)

type ReviewQuery = struct {
	Sort                     string
	Descending               bool
	Page, Size               int64
	UID                      *int64
	PendingOnly, BlockedOnly bool
}
type Row = struct {
	ID                      json.Marshaler
	UID                     json.Marshaler
	UUIDLower               json.Marshaler
	UUID                    json.Marshaler
	UserCreateDateTime      json.Marshaler
	PasswordUpdateDateTime  json.Marshaler
	Roles                   json.Marshaler
	AuthenticatorType       json.Marshaler
	UserDataBootstrapHint   json.Marshaler
	Email                   json.Marshaler
	Username                json.Marshaler
	UserNickname            json.Marshaler
	Avatar                  json.Marshaler
	UserBannerImage         json.Marshaler
	Signature               json.Marshaler
	InvitationCode          json.Marshaler
	Gender                  json.Marshaler
	Label                   json.Marshaler
	UserBirthday            json.Marshaler
	EnableCookie            json.Marshaler
	ThemeType               json.Marshaler
	ThemeColor              json.Marshaler
	ThemeColorCustom        json.Marshaler
	Wallpaper               json.Marshaler
	ColoredSideBar          json.Marshaler
	DataSaverMode           json.Marshaler
	NoSearchRecommendations json.Marshaler
	NoRelatedVideos         json.Marshaler
	NoRecentSearch          json.Marshaler
	NoViewHistory           json.Marshaler
	OpenInNewWindow         json.Marshaler
	CurrentLocale           json.Marshaler
	Timezone                json.Marshaler
	UnitSystemType          json.Marshaler
	DevMode                 json.Marshaler
	SharpAppearanceMode     json.Marshaler
	FlatAppearanceMode      json.Marshaler
	TotalCount              json.Marshaler
	IsUpdatedAfterReview    json.Marshaler
	EditOperatorUUID        json.Marshaler
	EditDateTime            json.Marshaler
}
type Composite interface {
	SelfProfile(context.Context, string, string) (Row, *int64, string, bool, error)
	BootstrapProfile(context.Context, int64, string) (Row, bool, error)
	ReviewPage(context.Context, ReviewQuery) ([]Row, int64, error)
}
type CommentSender interface {
	CommentSender(context.Context, int64) (map[string]any, error)
}
type UploaderCheck interface {
	HasUploader(context.Context, string) (bool, error)
}

type RoleIdentitySource interface{ RoleIdentitySourceV1() string }

type CommunitySource interface{ CommunityProfileSourceV1() string }

// PublicAuthorSource identifies the versioned author fields readable by discussion pages.
type PublicAuthorSource interface{ PublicAuthorSourceV1() string }
