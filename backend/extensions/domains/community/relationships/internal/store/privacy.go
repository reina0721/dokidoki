package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (f *Feed) canView(ctx context.Context, target, viewer, token, key string) (bool, error) {
	settings, err := f.Privacy.RelationshipPrivacy(ctx, target)
	absence, missing := fault.As[interface {
		error
		PrivacySettingsAbsent() bool
	}](err)
	if missing && absence.PrivacySettingsAbsent() || fault.Is(err, mongo.ErrNoDocuments) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	// The two identifiers can coexist in a persisted profile. A more
	// restrictive entry also wins over duplicates of the same spelling.
	const (
		public = iota
		following
		private
	)
	level := public
	for _, entry := range settings {
		if entry.Key != "privacy."+key && entry.Key != "privary."+key {
			continue
		}
		switch entry.Visibility {
		case "public":
		case "following":
			level = max(level, following)
		default:
			level = private
		}
	}
	if level == public {
		return true, nil
	}
	ok, err := f.Accounts.ValidSession(ctx, Subject{UUID: viewer}, token)
	if err != nil || !ok {
		return false, err
	}
	if viewer == target {
		return true, nil
	}
	if level != following {
		return false, nil
	}
	err = f.primary("followings").FindOne(ctx, bson.M{"followerUuid": viewer, "followingUuid": target}, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	return err == nil, err
}
