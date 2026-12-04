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
	var doc struct {
		Privacy privacyDoc `bson:"privacy"`
	}
	col := dbconn.Database(p.Database).Collection("user-settings", options.Collection().SetReadPreference(readpref.Primary()))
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
	add("history", doc.Privacy.History)
	return entries, nil
}

type missingPrivacy struct{ error }

func (m missingPrivacy) Unwrap() error             { return m.error }
func (missingPrivacy) PrivacySettingsAbsent() bool { return true }
