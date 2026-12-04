package store

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func (SenderFacts) CommunityProfileSourceV1() string { return "profile_community_v1" }
func EnsureCommunity(ctx context.Context, db *mongo.Database, indexes ReadViews) error {
	return indexes.EnsureReadProjection(ctx, db, "profile_community_v1", "user-infos", "UUID", "uid", "username", "userNickname", "avatar")
}

func (SenderFacts) PublicAuthorSourceV1() string { return "profile_public_authors_v1" }
func EnsurePublicAuthor(ctx context.Context, db *mongo.Database, indexes ReadViews) error {
	return indexes.EnsureReadProjection(ctx, db, "profile_public_authors_v1", "user-infos", "UUID", "username", "userNickname", "avatar", "signature", "gender")
}
