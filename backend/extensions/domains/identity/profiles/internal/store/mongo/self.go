package store

import (
	"context"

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
	AuthFields  profile.AccountSource
	Invitations profile.InvitationLinks
}

func (p *Profiles) accounts() *mongo.Collection {
	return p.Adapter.Documents(p.Database.Database(), p.AuthFields.ReviewProfileSourceV1(), options.Collection().SetReadPreference(readpref.Primary()))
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
