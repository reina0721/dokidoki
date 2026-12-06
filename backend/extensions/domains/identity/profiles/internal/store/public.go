package store

import (
	"context"
	"errors"
	"regexp"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Names struct{ Database Source }

// NameAvailable performs an anchored, ReDoS-safe case-insensitive username uniqueness check.
func (p Names) NameAvailable(ctx context.Context, name, exclude string) (bool, error) {
	filter := bson.M{"username": bson.Regex{Pattern: "^" + regexp.QuoteMeta(name) + "$", Options: "i"}}
	if exclude != "" {
		filter["UUID"] = bson.M{"$ne": exclude}
	}
	err := dbconn.Database(p.Database).Collection("user-infos").FindOne(ctx, filter, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return true, nil
	}
	return false, err
}

func (p *Profiles) UpdateProfile(ctx context.Context, accountID string, uid int64, patch api.ProfilePatch) (api.Profile, error) {
	set := bson.M{"editDateTime": patch.EditedAt}
	if patch.Username != nil {
		set["username"] = *patch.Username
	}
	if patch.Nickname != nil {
		set["userNickname"] = *patch.Nickname
	}
	if patch.Avatar != nil {
		set["avatar"] = *patch.Avatar
	}
	if patch.BannerImage != nil {
		set["userBannerImage"] = *patch.BannerImage
	}
	if patch.Signature != nil {
		set["signature"] = *patch.Signature
	}
	if patch.Gender != nil {
		set["gender"] = *patch.Gender
	}
	if patch.Birthday != nil {
		set["userBirthday"] = *patch.Birthday
	}
	if patch.PendingReview != nil {
		set["isUpdatedAfterReview"] = *patch.PendingReview
	}
	if patch.EditorID != "" {
		set["editOperatorUUID"] = patch.EditorID
	}

	writeDoc := func(wctx context.Context) (profileDoc, error) {
		var saved profileDoc
		err := p.infos().FindOneAndUpdate(
			wctx,
			bson.M{"UUID": accountID},
			bson.M{
				"$set":         set,
				"$setOnInsert": bson.M{"UUID": accountID, "uid": uid, "createDateTime": clock.Now(p.Clock).UnixMilli()},
			},
			options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
		).Decode(&saved)
		if mongo.IsDuplicateKeyError(err) {
			return profileDoc{}, api.ErrUsernameTaken
		}
		return saved, err
	}

	var saved profileDoc
	var err error
	if patch.Avatar != nil && p.References != nil && p.Tx != nil {
		err = p.Tx.Within(ctx, func(tx context.Context) error {
			saved, err = writeDoc(tx)
			if err != nil {
				return err
			}
			return p.References.Attach(tx, accountID, "avatar", "profile/"+accountID, "avatar", *patch.Avatar)
		})
	} else {
		saved, err = writeDoc(ctx)
	}
	if err != nil {
		return api.Profile{}, err
	}
	if p.Cards != nil {
		p.Cards.InvalidateCard(accountID, uid)
	}
	return toAPIProfile(saved, nil), nil
}

func (p *Profiles) GetPublicProfile(ctx context.Context, uid int64, viewerAccountID string) (api.Profile, error) {
	if p.Accounts == nil {
		return api.Profile{}, errors.New("account directory unavailable")
	}
	acc, found, err := p.Accounts.ByUID(ctx, uid)
	if err != nil {
		return api.Profile{}, err
	}
	if !found {
		return api.Profile{}, api.ErrNotFound
	}
	var follow bool
	if viewerAccountID != "" && viewerAccountID != acc.AccountID {
		if p.Blocking != nil {
			blocked, byOther, _, berr := p.Blocking.BlockRelations(ctx, viewerAccountID, acc.AccountID, uid)
			if berr != nil {
				return api.Profile{}, berr
			}
			if blocked || byOther {
				return api.Profile{}, api.ErrBlocked
			}
		}
		if p.Following != nil {
			follow, err = p.Following.IsFollowing(ctx, viewerAccountID, acc.AccountID)
			if err != nil {
				return api.Profile{}, err
			}
		}
	}
	var doc profileDoc
	err = p.infos().FindOne(ctx, bson.M{"uid": uid}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Profile{}, api.ErrNotFound
	}
	if err != nil {
		return api.Profile{}, err
	}
	out := toAPIProfile(doc, &acc)
	out.Email = "" // Public profiles never disclose email.
	out.IsFollowing = follow
	out.IsSelf = viewerAccountID != "" && viewerAccountID == acc.AccountID
	return out, nil
}
