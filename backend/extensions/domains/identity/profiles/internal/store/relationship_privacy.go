package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type RelationshipPrivacy struct{ Database Source }

func (p RelationshipPrivacy) RelationshipPrivacy(ctx context.Context, uuid string) ([]struct{ Key, Visibility string }, error) {
	var settings struct {
		Privacy []struct {
			Key        string `bson:"privaryId"`
			Visibility string `bson:"visibilitiesType"`
		} `bson:"userPrivaryVisibilitiesSetting"`
	}
	collection := dbconn.Database(p.Database).Collection("user-settings", options.Collection().SetReadPreference(readpref.Primary()))
	err := collection.FindOne(ctx, bson.M{"UUID": uuid}, options.FindOne().SetProjection(bson.M{"userPrivaryVisibilitiesSetting": 1})).Decode(&settings)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, missingPrivacy{err}
	}
	if err != nil {
		return nil, err
	}
	entries := make([]struct{ Key, Visibility string }, len(settings.Privacy))
	for i, setting := range settings.Privacy {
		entries[i].Key, entries[i].Visibility = setting.Key, setting.Visibility
	}
	return entries, nil
}

type missingPrivacy struct{ error }

func (m missingPrivacy) Unwrap() error             { return m.error }
func (missingPrivacy) PrivacySettingsAbsent() bool { return true }
