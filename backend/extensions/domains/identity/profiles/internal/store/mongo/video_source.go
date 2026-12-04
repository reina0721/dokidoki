package store

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func (SenderFacts) VideoDetailSourceV1() string { return "profile_video_detail_v1" }
func (SenderFacts) VideoAuthorSourceV1() string { return "profile_video_author_v1" }
func EnsureVideo(ctx context.Context, db *mongo.Database, views ReadViews) error {
	if err := views.EnsureReadProjection(ctx, db, SenderFacts{}.VideoDetailSourceV1(), "user-infos", "_id", "UUID", "uid", "username", "userNickname", "avatar", "userBannerImage", "signature", "_publicDetailRevision"); err != nil {
		return err
	}
	return views.EnsureReadProjection(ctx, db, SenderFacts{}.VideoAuthorSourceV1(), "user-infos", "_id", "UUID", "uid", "username", "userNickname", "avatar", "userBannerImage", "signature", "_publicDetailRevision", "gender", "label", "userBirthday", "userProfileMarkdown", "userLinkedAccounts", "userWebsite", "isUpdatedAfterReview", "editOperatorUUID", "editDateTime", "createDateTime", "__v", "id")
}
func (SenderFacts) VideoTagPayloadSourceV1() string { return "profile_video_tag_payload_v1" }

type LegacyPayload interface {
	EnsureLegacyPayload(context.Context, *mongo.Database, string, string, string) error
}

func EnsureVideoTagPayload(ctx context.Context, db *mongo.Database, views LegacyPayload) error {
	return views.EnsureLegacyPayload(ctx, db, SenderFacts{}.VideoTagPayloadSourceV1(), "user-infos", "uid")
}
