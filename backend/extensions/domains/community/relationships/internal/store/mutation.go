package store

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"strings"
	"sync"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

var (
	ErrOriginDenied  = errors.New("relationship origin denied")
	ErrFollowTarget  = errors.New("follow target not found")
	ErrFollowSelf    = errors.New("self follow")
	ErrFollowExists  = errors.New("already following")
	ErrFollowMissing = errors.New("missing or ambiguous relationship")
	ErrFollowArchive = errors.New("could not archive relationship")
	ErrFollowPrivate = errors.New("relationship list is private")
)

type Subject = struct {
	UUID string
	UID  *int64
}
type Database interface{ Database() *mongo.Database }
type Accounts interface {
	ProfileAccount(context.Context, Subject, string) (string, int64, error)
	ValidSession(context.Context, Subject, string) (bool, error)
}
type SessionLock interface {
	LockSession(context.Context, string, string) (int64, func() error, error)
}
type Profiles interface{ LookupByUUID(string, string) bson.M }
type Privacy interface {
	RelationshipPrivacy(context.Context, string) ([]struct{ Key, Visibility string }, error)
}
type Feed struct {
	Clock     clock.Source
	Admission admission.Policy
	DB        Database
	Tx        transaction.Transactor
	Accounts  Accounts
	Locks     SessionLock
	Profiles  Profiles
	Privacy   Privacy
}

var ErrInvalidSession = errors.New("invalid relationship session")

func sessionError(err error) error {
	var reason interface{ AccountLockReason() string }
	if errors.As(err, &reason) && (reason.AccountLockReason() == "user" || reason.AccountLockReason() == "session") {
		return ErrInvalidSession
	}
	return err
}
func (f *Feed) primary(name string) *mongo.Collection {
	return f.DB.Database().Collection(name, options.Collection().SetReadPreference(readpref.Primary()))
}

func (f *Feed) Target(ctx context.Context, uid int64) (string, error) {
	uuid, _, err := f.Accounts.ProfileAccount(ctx, Subject{UID: &uid}, "")
	if errors.Is(err, mongo.ErrNoDocuments) || (err == nil && uuid == "") {
		return "", ErrFollowTarget
	}
	return uuid, err
}

func (f *Feed) Change(ctx context.Context, actor, token string, uid int64, remove bool) error {
	if actor == "" {
		return ErrInvalidSession
	}
	var allowRemoval func() bool
	if remove && f.Admission != nil {
		allowRemoval = sync.OnceValue(func() bool { return admission.AllowOrigin(ctx, f.Admission, admission.Guarded) })
	}
	return f.Tx.Within(ctx, func(tx context.Context) error {
		target, targetErr := f.Target(tx, uid)
		if target == actor {
			return ErrFollowSelf
		}
		_, restore, err := f.Locks.LockSession(tx, actor, token)
		if err != nil {
			return sessionError(err)
		}
		if targetErr != nil {
			return targetErr
		}
		if allowRemoval != nil && !allowRemoval() {
			return ErrOriginDenied
		}
		c := f.DB.Database().Collection("followings")
		match := bson.M{"followerUuid": actor, "followingUuid": target}
		now := clock.Now(f.Clock).UnixMilli()
		if remove {
			cur, err := c.Find(tx, match, options.Find().SetLimit(2).SetProjection(documentFields("followerUuid followingUuid followingType isFavorite followingEditDateTime followingCreateTime")))
			if err != nil {
				return err
			}
			var rows []bson.M
			if err := cur.All(tx, &rows); err != nil {
				return err
			}
			if len(rows) != 1 {
				return ErrFollowMissing
			}
			record := rows[0]
			record["unfollowingReasonType"], record["unfollowingDateTime"], record["unfollowingEditDateTime"], record["unfollowingCreateTime"] = "normal", now, now, now
			record["__v"] = 0
			if _, err := f.DB.Database().Collection("unfollowings").InsertOne(tx, record); err != nil {
				if mongo.IsDuplicateKeyError(err) {
					return ErrFollowArchive
				}
				return err
			}
			match["_id"] = record["_id"]
			res, err := c.DeleteOne(tx, match)
			if err != nil {
				return err
			}
			if res.DeletedCount != 1 {
				return ErrFollowMissing
			}
		} else {
			err := c.FindOne(tx, match, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
			if err == nil {
				return ErrFollowExists
			}
			if !errors.Is(err, mongo.ErrNoDocuments) {
				return err
			}
			match["followingType"], match["isFavorite"], match["followingEditDateTime"], match["followingCreateTime"], match["__v"] = "normal", false, now, now, 0
			if _, err = c.InsertOne(tx, match); err != nil {
				return err
			}
		}
		return restore()
	})
}
func documentFields(names string) bson.M {
	out := bson.M{}
	for _, name := range strings.Fields(names) {
		out[name] = 1
	}
	return out
}
