package store

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type Source interface{ Database() *mongo.Database }
type AccountProjection interface {
	ProfileSourceCollection() string
	SelfProfileSource(uuid, token string) (mongo.Pipeline, bson.M)
	BootstrapProfileSource(uid int64, hint string) (mongo.Pipeline, bson.M)
	ReviewProfileSource(blocked bool) (mongo.Pipeline, bson.M)
	LookupPublicProfile(context.Context, int64) (map[string]any, error)
}
type InvitationProjection interface{ InvitationProfileProjection() mongo.Pipeline }
type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
}
type Profiles struct {
	References  AssetReferences
	Tx          transaction.Transactor
	Clock       clock.Source
	Adapter     Documents
	Database    Source
	Accounts    identity.Accounts
	Blocking    identity.Blocking
	Following   identity.Following
	AuthFields  AccountProjection
	Invitations InvitationProjection
}

func (p *Profiles) accounts() *mongo.Collection {
	return p.Adapter.Documents(p.Database.Database(), p.AuthFields.ProfileSourceCollection(), options.Collection().SetReadPreference(readpref.Primary()))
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
	return p.Adapter.AggregateRows(ctx, c, pipeline, p.Adapter.SimpleCollation())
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
		for _, stage := range p.Invitations.InvitationProfileProjection() {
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
	stages, fields := p.AuthFields.SelfProfileSource(uuid, token)
	return p.privateProfile(ctx, stages, fields, false)
}

func (p *Profiles) Bootstrap(ctx context.Context, uid int64, hint string) (profile.Fields, error) {
	if uid < 0 || uid > (1<<53-1) || hint == "" {
		return nil, errors.Join(profile.ErrMissing, mongo.ErrNoDocuments)
	}
	stages, fields := p.AuthFields.BootstrapProfileSource(uid, hint)
	return p.privateProfile(ctx, stages, fields, true)
}
