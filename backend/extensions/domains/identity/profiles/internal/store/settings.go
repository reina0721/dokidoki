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
				// Expand non-empty legacy struct fields into dotted paths so unspecified
				// privacy fields are never clobbered.
				if priv.Favorites != "" {
					set["privacy.favorites"] = priv.Favorites
				}
				if priv.Following != "" {
					set["privacy.following"] = priv.Following
				}
				if priv.Followers != "" {
					set["privacy.followers"] = priv.Followers
				}
				if priv.History != "" {
					set["privacy.history"] = priv.History
				}
				if priv.LinkedAccounts != "" {
					set["privacy.linkedAccounts"] = priv.LinkedAccounts
				}
				if priv.Website != "" {
					set["privacy.website"] = priv.Website
				}
				if priv.TimelineRange != "" {
					set["privacy.timelineRange"] = priv.TimelineRange
				}
				if priv.AllowDirectMessage != "" {
					set["privacy.allowDirectMessage"] = priv.AllowDirectMessage
				}
				if priv.AllowMention != "" {
					set["privacy.allowMention"] = priv.AllowMention
				}
				if priv.DefaultOriginalImageDownload != "" {
					set["privacy.defaultOriginalImageDownload"] = priv.DefaultOriginalImageDownload
				}
				if priv.DefaultWatermarkEnabled {
					set["privacy.defaultWatermarkEnabled"] = true
				}
				if priv.WatermarkText != "" {
					set["privacy.watermarkText"] = priv.WatermarkText
				}
				if priv.DisallowSearchIndexing {
					set["privacy.disallowSearchIndexing"] = true
				}
				if priv.DisallowAICrawling {
					set["privacy.disallowAICrawling"] = true
				}
				if priv.InvisibleVisit {
					set["privacy.invisibleVisit"] = true
				}
				if priv.ShowRecentVisitors != "" {
					set["privacy.showRecentVisitors"] = priv.ShowRecentVisitors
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
