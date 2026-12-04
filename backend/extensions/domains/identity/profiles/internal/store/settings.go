package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (p *Profiles) Settings(ctx context.Context, uuid string) (profile.Fields, error) {
	return oneProfile((dbconn.Adapters{}).Documents(dbconn.Database(p.Database), "user-settings").FindOne(ctx, bson.M{"UUID": uuid}, options.FindOne().SetProjection(profileProjection(profileUI+" uid editDateTime showCssDoodle userPrivaryVisibilitiesSetting userLinkedAccountsVisibilitiesSetting userWebsitePrivacySetting"))))
}

func (p *Profiles) SaveSettings(ctx context.Context, uuid string, uid int64, patch profile.Fields) error {
	patch, err := storedPatch(patch, true)
	if err != nil {
		return err
	}
	_, err = dbconn.Database(p.Database).Collection("user-settings").UpdateOne(ctx, bson.M{"uid": uid}, bson.M{"$set": patch, "$setOnInsert": bson.M{"UUID": uuid, "createDateTime": clock.Now(p.Clock).UnixMilli()}}, options.UpdateOne().SetUpsert(true))
	return err
}
