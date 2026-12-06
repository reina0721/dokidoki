package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type Source = dbconn.Connection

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
}

type profileDoc struct {
	UUID          string `bson:"UUID"`
	UID           int64  `bson:"uid"`
	Username      string `bson:"username"`
	Nickname      string `bson:"userNickname,omitempty"`
	Avatar        string `bson:"avatar,omitempty"`
	BannerImage   string `bson:"userBannerImage,omitempty"`
	Signature     string `bson:"signature,omitempty"`
	Gender        string `bson:"gender,omitempty"`
	Birthday      string `bson:"userBirthday,omitempty"`
	PendingReview bool   `bson:"isUpdatedAfterReview,omitempty"`
	CreatedAt     int64  `bson:"createDateTime,omitempty"`
	EditedAt      int64  `bson:"editDateTime,omitempty"`
}

type privacyDoc struct {
	Favorites      string `bson:"favorites,omitempty"`
	Following      string `bson:"following,omitempty"`
	Followers      string `bson:"followers,omitempty"`
	History        string `bson:"history,omitempty"`
	LinkedAccounts string `bson:"linkedAccounts,omitempty"`
	Website        string `bson:"website,omitempty"`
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
	EditedAt                int64      `bson:"editDateTime,omitempty"`
}

func (p *Profiles) infos() *mongo.Collection {
	return dbconn.Database(p.Database).Collection("user-infos", options.Collection().SetReadPreference(readpref.Primary()))
}

func (p *Profiles) settingsCol() *mongo.Collection {
	return dbconn.Database(p.Database).Collection("user-settings", options.Collection().SetReadPreference(readpref.Primary()))
}

func toAPIProfile(d profileDoc, acc *AccountSummary) api.Profile {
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
		ShowCSSDoodle: d.ShowCSSDoodle,
		Privacy: api.PrivacySettings{
			Favorites:      d.Privacy.Favorites,
			Following:      d.Privacy.Following,
			Followers:      d.Privacy.Followers,
			History:        d.Privacy.History,
			LinkedAccounts: d.Privacy.LinkedAccounts,
			Website:        d.Privacy.Website,
		},
		UpdatedAt: d.EditedAt,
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
	prof := toAPIProfile(info, &acc)
	prof.IsSelf = true
	return prof, settings, nil
}
