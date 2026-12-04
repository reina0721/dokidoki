package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type Source = dbconn.Connection
type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
}
type Profiles struct {
	References AssetReferences
	Tx         transaction.Transactor
	Clock      clock.Source

	Database  Source
	Accounts  identity.Accounts
	Blocking  identity.Blocking
	Following identity.Following
}

func (p *Profiles) accounts() *mongo.Collection {
	return (dbconn.Adapters{}).Documents(dbconn.Database(p.Database), profileAccountCollection, options.Collection().SetReadPreference(readpref.Primary()))
}

func profileProjection(names string) bson.M {
	projection := bson.M{}
	for _, name := range strings.Fields(names) {
		projection[name] = 1
	}
	return projection
}

func profileFrom(projection bson.M, alias, names string) {
	for _, name := range strings.Fields(names) {
		projection[name] = "$" + alias + "." + name
	}
}

func joinProfile(collection, foreign, alias string, preserve bool) bson.A {
	return bson.A{bson.M{"$lookup": bson.M{"from": collection, "localField": "UUID", "foreignField": foreign, "as": alias}}, bson.M{"$unwind": bson.M{"path": "$" + alias, "preserveNullAndEmptyArrays": preserve}}}
}

func oneProfile(result *mongo.SingleResult) (profile.Fields, error) {
	var row profile.Fields
	err := result.Decode(&row)
	return row, err
}

func (p *Profiles) profileRows(ctx context.Context, c *mongo.Collection, pipeline bson.A) ([]profile.Fields, error) {
	return (dbconn.Adapters{}).AggregateRows(ctx, c, pipeline, (dbconn.Adapters{}).SimpleCollation())
}

const profileBasic = "username userNickname avatar userBannerImage signature"
const profileUI = "enableCookie themeType themeColor themeColorCustom wallpaper coloredSideBar dataSaverMode noSearchRecommendations noRelatedVideos noRecentSearch noViewHistory openInNewWindow currentLocale timezone unitSystemType devMode sharpAppearanceMode flatAppearanceMode"

func accountStages(source mongo.Pipeline) bson.A {
	stages := make(bson.A, 0, len(source))
	for _, stage := range source {
		stages = append(stages, stage)
	}
	return stages
}

func (p *Profiles) privateProfile(ctx context.Context, source mongo.Pipeline, project bson.M, bootstrap bool) (profile.Fields, error) {
	stages := accountStages(source)
	stages = append(stages, joinProfile("user-infos", "UUID", "profile", true)...)
	profileFrom(project, "profile", profileBasic)
	if bootstrap {
		stages = append(stages, joinProfile("user-settings", "UUID", "settings", true)...)
		profileFrom(project, "settings", profileUI)
	} else {
		for _, stage := range invitationProfileProjection() {
			stages = append(stages, stage)
		}
		project["invitationCode"] = "$invitation.invitationCode"
		profileFrom(project, "profile", "gender label userBirthday")
	}
	rows, err := p.profileRows(ctx, p.accounts(), append(stages, bson.M{"$limit": 2}, bson.M{"$project": project}))
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errors.Join(profile.ErrMissing, mongo.ErrNoDocuments)
	}
	if len(rows) > 1 {
		return nil, errors.New("multiple records joined to a private user profile")
	}
	return rows[0], nil
}

func (p *Profiles) Self(ctx context.Context, uuid, token string) (profile.Fields, error) {
	if uuid == "" || token == "" {
		return nil, errors.Join(profile.ErrMissing, mongo.ErrNoDocuments)
	}
	stages, fields := selfProfileSource(uuid, token)
	return p.privateProfile(ctx, stages, fields, false)
}

func (p *Profiles) Bootstrap(ctx context.Context, uid int64, hint string) (profile.Fields, error) {
	if uid < 0 || uid > (1<<53-1) || hint == "" {
		return nil, errors.Join(profile.ErrMissing, mongo.ErrNoDocuments)
	}
	stages, fields := bootstrapProfileSource(uid, hint)
	return p.privateProfile(ctx, stages, fields, true)
}
