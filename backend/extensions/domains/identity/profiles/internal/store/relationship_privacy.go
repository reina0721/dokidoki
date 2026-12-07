package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type RelationshipPrivacy struct{ Database Source }

func (p RelationshipPrivacy) RelationshipPrivacy(ctx context.Context, uuid string) ([]struct{ Key, Visibility string }, error) {
	var doc struct {
		Privacy privacyDoc `bson:"privacy"`
	}
	col := docconn.Database(p.Database).Collection("user-settings", options.Collection().SetReadPreference(readpref.Primary()))
	err := col.FindOne(ctx, bson.M{"UUID": uuid}, options.FindOne().SetProjection(bson.M{"privacy": 1})).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, missingPrivacy{err}
	}
	if err != nil {
		return nil, err
	}
	var entries []struct{ Key, Visibility string }
	add := func(k, v string) {
		if v != "" {
			entries = append(entries, struct{ Key, Visibility string }{Key: k, Visibility: v})
		}
	}
	add("following", doc.Privacy.Following)
	add("followers", doc.Privacy.Followers)
	add("favorites", doc.Privacy.Favorites)
	add("likes", doc.Privacy.Likes)
	add("coins", doc.Privacy.Coins)
	add("history", doc.Privacy.History)
	return entries, nil
}

func defaultInteractionPrivacy(d privacyDoc) api.InteractionPrivacy {
	out := api.InteractionPrivacy{
		TimelineRange:                d.TimelineRange,
		AllowDirectMessage:           d.AllowDirectMessage,
		AllowMention:                 d.AllowMention,
		DefaultOriginalImageDownload: d.DefaultOriginalImageDownload,
		DefaultWatermarkEnabled:      d.DefaultWatermarkEnabled,
		WatermarkText:                d.WatermarkText,
		DisallowSearchIndexing:       d.DisallowSearchIndexing,
		DisallowAICrawling:           d.DisallowAICrawling,
	}
	if out.TimelineRange == "" {
		out.TimelineRange = "all"
	}
	if out.AllowDirectMessage == "" {
		out.AllowDirectMessage = "everyone"
	}
	if out.AllowMention == "" {
		out.AllowMention = "everyone"
	}
	if out.DefaultOriginalImageDownload == "" {
		out.DefaultOriginalImageDownload = "allow"
	}
	return out
}

func (p RelationshipPrivacy) InteractionPrivacy(ctx context.Context, accountID string) (api.InteractionPrivacy, error) {
	if accountID == "" {
		return defaultInteractionPrivacy(privacyDoc{}), nil
	}
	var doc struct {
		Privacy privacyDoc `bson:"privacy"`
	}
	col := docconn.Database(p.Database).Collection("user-settings", options.Collection().SetReadPreference(readpref.Primary()))
	err := col.FindOne(ctx, bson.M{"UUID": accountID}, options.FindOne().SetProjection(bson.M{"privacy": 1})).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return defaultInteractionPrivacy(privacyDoc{}), nil
	}
	if err != nil {
		return api.InteractionPrivacy{}, err
	}
	return defaultInteractionPrivacy(doc.Privacy), nil
}

type missingPrivacy struct{ error }

func (m missingPrivacy) Unwrap() error             { return m.error }
func (missingPrivacy) PrivacySettingsAbsent() bool { return true }
