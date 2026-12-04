package store

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type SenderFacts struct {
	Database Source
	Adapter  Documents
}

func (p SenderFacts) CommentSender(ctx context.Context, uid int64) (map[string]any, error) {
	row, err := oneProfile(p.Adapter.Documents(p.Database.Database(), "user-infos").FindOne(ctx, bson.M{"uid": uid}, options.FindOne().SetProjection(profileProjection("username userNickname avatar userBannerImage signature gender"))))
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make(map[string]any, len(row))
	for key := range row {
		out[key] = profile.ProjectValue(row, key)
	}
	return out, nil
}

func (p SenderFacts) HasUploader(ctx context.Context, uuid string) (bool, error) {
	err := p.Database.Database().Collection("user-infos").FindOne(ctx, bson.M{"UUID": uuid}, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	return err == nil, err
}

func (SenderFacts) RoleIdentitySourceV1() string { return "profile_rbac_identity_v1" }
