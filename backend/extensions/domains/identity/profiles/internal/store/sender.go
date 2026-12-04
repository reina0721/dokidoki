package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type SenderFacts struct {
	Database Source
}

func (p SenderFacts) CommentSender(ctx context.Context, uid int64) (map[string]any, error) {
	var d profileDoc
	err := dbconn.Database(p.Database).Collection("user-infos").FindOne(ctx, bson.M{"uid": uid}).Decode(&d)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"username":        d.Username,
		"userNickname":    d.Nickname,
		"avatar":          d.Avatar,
		"userBannerImage": d.BannerImage,
		"signature":       d.Signature,
		"gender":          d.Gender,
	}, nil
}

func (p SenderFacts) HasUploader(ctx context.Context, uuid string) (bool, error) {
	err := dbconn.Database(p.Database).Collection("user-infos").FindOne(ctx, bson.M{"UUID": uuid}, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	return err == nil, err
}

func (p SenderFacts) BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]api.ProfileCard, error) {
	out := make(map[string]api.ProfileCard, len(accountIDs))
	if len(accountIDs) == 0 {
		return out, nil
	}
	cur, err := dbconn.Database(p.Database).Collection("user-infos").Find(ctx, bson.M{"UUID": bson.M{"$in": accountIDs}})
	if err != nil {
		return nil, err
	}
	var docs []profileDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	for _, d := range docs {
		out[d.UUID] = api.ProfileCard{
			AccountID: d.UUID,
			UID:       d.UID,
			Username:  d.Username,
			Nickname:  d.Nickname,
			Avatar:    d.Avatar,
			Signature: d.Signature,
			Gender:    d.Gender,
		}
	}
	return out, nil
}

func (p SenderFacts) BatchByUIDs(ctx context.Context, uids []int64) (map[int64]api.ProfileCard, error) {
	out := make(map[int64]api.ProfileCard, len(uids))
	if len(uids) == 0 {
		return out, nil
	}
	cur, err := dbconn.Database(p.Database).Collection("user-infos").Find(ctx, bson.M{"uid": bson.M{"$in": uids}})
	if err != nil {
		return nil, err
	}
	var docs []profileDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	for _, d := range docs {
		out[d.UID] = api.ProfileCard{
			AccountID: d.UUID,
			UID:       d.UID,
			Username:  d.Username,
			Nickname:  d.Nickname,
			Avatar:    d.Avatar,
			Signature: d.Signature,
			Gender:    d.Gender,
		}
	}
	return out, nil
}

func (p SenderFacts) PreferencesByAccountID(ctx context.Context, accountID string) (api.UserPreferences, bool, error) {
	if accountID == "" {
		return api.UserPreferences{}, false, nil
	}
	var doc settingsDoc
	err := dbconn.Database(p.Database).Collection("user-settings").FindOne(ctx, bson.M{"UUID": accountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.UserPreferences{}, false, nil
	}
	if err != nil {
		return api.UserPreferences{}, false, err
	}
	s := toAPISettings(doc)
	return api.UserPreferences{
		Locale:        s.Locale,
		Timezone:      s.Timezone,
		UnitSystem:    s.UnitSystem,
		ReducedMotion: s.ReducedMotion,
	}, true, nil
}
