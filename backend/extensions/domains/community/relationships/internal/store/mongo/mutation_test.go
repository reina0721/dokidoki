package store

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/relations"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/principals"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type lockBarrier struct {
	relations.Locks
	before chan struct{}
	resume chan struct{}
	once   sync.Once
}

func (b *lockBarrier) LockSession(ctx context.Context, uuid, token string) (int64, func() error, error) {
	b.once.Do(func() { close(b.before) })
	select {
	case <-ctx.Done():
		return 0, nil, ctx.Err()
	case <-b.resume:
	}
	return b.Locks.LockSession(ctx, uuid, token)
}
func TestCredentialRotationBetweenTargetReadAndRelationshipWrite(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	native := mongoadapters.ForDatabase(db)
	accounts := principals.New(t, native)
	if _, err := db.Collection("user-auths").InsertMany(ctx, []bson.M{{"UUID": "owner", "uid": 1, "token": "old", "_blockWriteLock": "preimage"}, {"UUID": "target", "uid": 2, "token": "other"}}); err != nil {
		t.Fatal(err)
	}
	locks := &lockBarrier{Locks: accounts, before: make(chan struct{}), resume: make(chan struct{})}
	s := relations.Service{Writes: &Feed{DB: native}, Tx: native, Accounts: accounts, Locks: locks}
	done := make(chan error, 1)
	go func() { done <- s.Change(ctx, "owner", "old", 2, false) }()
	select {
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	case <-locks.before:
	}
	err := accounts.Logout(ctx, "owner", "old", "rotated", "changed", 123)
	close(locks.resume)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	case err := <-done:
		if !errors.Is(err, relations.ErrInvalidSession) {
			t.Fatalf("stale relationship write %v", err)
		}
	}
	for _, name := range []string{"followings", "unfollowings"} {
		if n, err := db.Collection(name).CountDocuments(ctx, bson.D{}); err != nil || n != 0 {
			t.Fatalf("%s count %d, %v", name, n, err)
		}
	}
	if err := db.Collection("user-auths").FindOne(ctx, bson.M{"UUID": "owner", "token": "rotated", "_blockWriteLock": "preimage"}).Err(); err != nil {
		t.Fatal(err)
	}
	if err := s.Change(ctx, "owner", "rotated", 2, false); err != nil {
		t.Fatal(err)
	}
	if err := s.Change(ctx, "owner", "rotated", 2, true); err != nil {
		t.Fatal(err)
	}
	if err := db.Collection("user-auths").FindOne(ctx, bson.M{"UUID": "owner", "token": "rotated", "_blockWriteLock": "preimage"}).Err(); err != nil {
		t.Fatal("lost owner preimage", err)
	}
}
