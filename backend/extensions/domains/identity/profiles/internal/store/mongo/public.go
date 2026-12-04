package store

import (
	"context"

	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (p *Profiles) SaveProfile(ctx context.Context, uuid string, uid int64, patch profile.Fields) (profile.Fields, error) {
	return p.saveProfile(ctx, uuid, uid, patch, false)
}
func (p *Profiles) SaveUpdatedProfile(ctx context.Context, uuid string, uid int64, patch profile.Fields) (profile.Fields, error) {
	return p.saveProfile(ctx, uuid, uid, patch, true)
}

type nameConflict struct{ error }

func (e nameConflict) Unwrap() error           { return e.error }
func (nameConflict) ProfileNameConflict() bool { return true }
func (p *Profiles) saveProfile(ctx context.Context, uuid string, uid int64, patch profile.Fields, createIDs bool) (profile.Fields, error) {
	patch, err := storedPatch(patch, createIDs)
	if err != nil {
		return nil, err
	}
	return (profile.AvatarWrite{Tx: p.Tx, References: p.References, Write: p.writeProfile}).Save(ctx, uuid, uid, patch)
}

func (p *Profiles) writeProfile(ctx context.Context, uuid string, uid int64, patch profile.Fields) (profile.Fields, error) {
	row, err := oneProfile(p.Adapter.Documents(p.Database.Database(), "user-infos").FindOneAndUpdate(ctx, bson.M{"UUID": uuid, "uid": uid}, bson.M{"$set": patch, "$inc": bson.M{"_publicDetailRevision": int64(1)}, "$setOnInsert": bson.M{"createDateTime": clock.Now(p.Clock).UnixMilli()}}, options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)))
	delete(row, "_publicDetailRevision")
	if mongo.IsDuplicateKeyError(err) {
		return nil, nameConflict{err}
	}
	return row, err
}

type Names struct{ Database Source }

func (p Names) NameAvailable(ctx context.Context, name, exclude string) (bool, error) {
	filter := bson.M{"username": bson.Regex{Pattern: "\\b" + name + "\\b", Options: "i"}}
	if exclude != "" {
		filter["UUID"] = bson.M{"$ne": exclude}
	}
	err := p.Database.Database().Collection("user-infos").FindOne(ctx, filter, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return true, nil
	}
	return false, err
}

func (p *Profiles) Exists(ctx context.Context, uid int64) (bool, error) {
	count, err := p.Database.Database().Collection("user-infos").CountDocuments(ctx, bson.M{"uid": uid}, options.Count().SetLimit(2))
	return count == 1, err
}

func (p *Profiles) PublicProfile(ctx context.Context, uid int64, viewer, token string) (profile.Fields, profile.Visibility, error) {
	return (profile.PublicView{AuthFields: p.AuthFields, Accounts: p.Accounts, Blocking: p.Blocking, Following: p.Following, Read: p.publicFields}).PublicProfile(ctx, uid, viewer, token)
}
func (p *Profiles) publicFields(ctx context.Context, uid int64) (profile.Fields, error) {
	return oneProfile(p.Adapter.Documents(p.Database.Database(), "user-infos").FindOne(ctx, bson.M{"uid": uid}, options.FindOne().SetProjection(profileProjection(profileBasic+" label gender"))))
}
