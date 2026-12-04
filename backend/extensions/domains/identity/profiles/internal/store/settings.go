package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (p *Profiles) GetSettings(ctx context.Context, accountID string) (api.Settings, error) {
	var doc settingsDoc
	err := p.settingsCol().FindOne(ctx, bson.M{"UUID": accountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return toAPISettings(settingsDoc{}), nil
	}
	if err != nil {
		return api.Settings{}, err
	}
	return toAPISettings(doc), nil
}

func (p *Profiles) UpdateSettings(ctx context.Context, accountID string, uid int64, fields map[string]any, now int64) (api.Settings, error) {
	set := bson.M{"editDateTime": now}
	for k, v := range fields {
		if k == "privacy" {
			if priv, ok := v.(api.PrivacySettings); ok {
				set[k] = privacyDoc{
					Favorites:      priv.Favorites,
					Following:      priv.Following,
					Followers:      priv.Followers,
					History:        priv.History,
					LinkedAccounts: priv.LinkedAccounts,
					Website:        priv.Website,
				}
				continue
			}
		}
		set[k] = v
	}
	var doc settingsDoc
	err := p.settingsCol().FindOneAndUpdate(
		ctx,
		bson.M{"UUID": accountID},
		bson.M{"$set": set, "$setOnInsert": bson.M{"UUID": accountID, "uid": uid, "createDateTime": now}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&doc)
	if err != nil {
		return api.Settings{}, err
	}
	return toAPISettings(doc), nil
}
