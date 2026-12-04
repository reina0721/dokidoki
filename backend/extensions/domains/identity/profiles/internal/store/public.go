package store

import (
	"context"
	"errors"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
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
	value, updatesAvatar := patch["avatar"]
	name, _ := value.(string)
	if !updatesAvatar || p.References == nil {
		return p.writeProfile(ctx, uuid, uid, patch)
	}
	var saved profile.Fields
	err = p.Tx.Within(ctx, func(tx context.Context) error {
		var err error
		saved, err = p.writeProfile(tx, uuid, uid, patch)
		if err != nil {
			return err
		}
		return p.References.Attach(tx, strconv.FormatInt(uid, 10), "avatar", "profile/"+uuid, "avatar", name)
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}
func (p *Profiles) writeProfile(ctx context.Context, uuid string, uid int64, patch profile.Fields) (profile.Fields, error) {
	row, err := oneProfile((dbconn.Adapters{}).Documents(dbconn.Database(p.Database), "user-infos").FindOneAndUpdate(ctx, bson.M{"UUID": uuid, "uid": uid}, bson.M{"$set": patch, "$inc": bson.M{"_publicDetailRevision": int64(1)}, "$setOnInsert": bson.M{"createDateTime": clock.Now(p.Clock).UnixMilli()}}, options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)))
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
	err := dbconn.Database(p.Database).Collection("user-infos").FindOne(ctx, filter, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return true, nil
	}
	return false, err
}

func (p *Profiles) Exists(ctx context.Context, uid int64) (bool, error) {
	count, err := dbconn.Database(p.Database).Collection("user-infos").CountDocuments(ctx, bson.M{"uid": uid}, options.Count().SetLimit(2))
	return count == 1, err
}

func (p *Profiles) PublicProfile(ctx context.Context, uid int64, viewer, token string) (profile.Fields, profile.Visibility, error) {
	var state profile.Visibility
	account, err := p.lookupPublicProfile(ctx, uid)
	if err != nil {
		return nil, state, err
	}
	target, _ := account["UUID"].(string)
	if target == "" {
		return nil, state, mongo.ErrNoDocuments
	}
	trusted := false
	if viewer != "" && token != "" {
		_, _, err := p.Accounts.ProfileAccount(ctx, identity.Subject{UUID: viewer}, token)
		reason, absent := fault.As[interface {
			error
			AccountAbsent() bool
		}](err)
		if err != nil && !(absent && reason.AccountAbsent()) && !errors.Is(err, mongo.ErrNoDocuments) {
			return nil, state, err
		}
		trusted = err == nil
	}
	follow := false
	if trusted {
		state.Blocked, state.ByOther, state.Hidden, err = p.Blocking.BlockRelations(ctx, viewer, target, uid)
		if err != nil {
			return nil, state, err
		}
		if state.Blocked {
			return nil, state, nil
		}
		if viewer != target {
			follow, err = p.Following.IsFollowing(ctx, viewer, target)
			if err != nil {
				return nil, state, err
			}
		}
	}
	data, err := oneProfile((dbconn.Adapters{}).Documents(dbconn.Database(p.Database), "user-infos").FindOne(ctx, bson.M{"uid": uid}, options.FindOne().SetProjection(profileProjection(profileBasic+" label gender"))))
	if err != nil {
		return nil, state, err
	}
	for _, key := range []string{"roles", "userCreateDateTime"} {
		if v, ok := account[key]; ok {
			data[key] = v
		}
	}
	data["isFollowing"], data["isSelf"] = follow, viewer == target
	return data, state, nil
}
