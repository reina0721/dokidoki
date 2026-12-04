package store

import (
	"context"
	"errors"
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/mutation"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/principals"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type rejectOrigin struct {
	admission.Policy
	calls int
}

func (p *rejectOrigin) AllowOrigin(_ context.Context, c admission.Class) bool {
	if c != admission.Guarded {
		panic("unexpected origin class")
	}
	p.calls++
	return false
}
func TestBlockMutationsMongo(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	accounts, live, archive := db.Collection("user-auths"), db.Collection("blocklists"), db.Collection("unblocklists")
	_, err := accounts.InsertMany(ctx, []bson.M{
		{"UUID": "owner", "uid": float64(5), "token": "valid", "_blockWriteLock": "old"},
		{"UUID": "target", "uid": int32(6), "token": "other"},
	})
	if err != nil {
		t.Fatal(err)
	}
	native := mongoadapters.ForDatabase(db)
	base := principals.New(t, native)
	store := &mutation.Writer{Rules: &Blocks{DB: native}, Tx: native, Accounts: base, Locks: base}
	user := rules.BlockMutation{Kind: rules.BlockUser, TargetUID: 6, MaxBeforeInsert: 500}
	mutate := func(uuid, token string, m rules.BlockMutation, want error) {
		t.Helper()
		if err := store.Write(ctx, uuid, token, m); !errors.Is(err, want) {
			t.Fatalf("write %s (remove=%v) got %v, want %v", m.Kind, m.Remove, err, want)
		}
	}
	mutate("", "valid", user, rules.ErrBlockUserMissing)
	mutate("owner", "", user, rules.ErrBlockSession)
	mutate("owner", "stale", user, rules.ErrBlockSession)
	mutate("target", "stale", user, rules.ErrBlockSelf)
	policy := new(rejectOrigin)
	store.Admission = policy
	mutate("owner", "stale", user, rules.ErrBlockSession)
	mutate("owner", "valid", user, rules.ErrBlockSession)
	if policy.calls != 1 {
		t.Fatal("origin check before session proof", policy.calls)
	}
	if err := accounts.FindOne(ctx, bson.M{"UUID": "owner", "_blockWriteLock": "old"}).Err(); err != nil {
		t.Fatal("session lock preimage lost", err)
	}
	for _, c := range []*mongo.Collection{live, archive} {
		if n, err := c.CountDocuments(ctx, bson.M{}); err != nil || n != 0 {
			t.Fatal("origin rejection persisted a mutation", n, err)
		}
	}
	store.Admission = nil
	mutate("owner", "valid", user, nil)
	mutate("owner", "valid", user, rules.ErrBlockExists)
	var saved struct {
		ID  bson.ObjectID `bson:"_id"`
		UID int64         `bson:"operatorUid"`
	}
	match := bson.M{"operatorUUID": "owner", "value": "target", "type": "block"}
	if err := live.FindOne(ctx, match).Decode(&saved); err != nil || saved.UID != 5 {
		t.Fatalf("active row: %+v, %v", saved, err)
	}
	user.Remove = true
	if _, err := archive.InsertOne(ctx, bson.M{"_id": saved.ID, "sentinel": true}); err != nil {
		t.Fatal(err)
	}
	if err := store.Write(ctx, "owner", "valid", user); !mongo.IsDuplicateKeyError(err) {
		t.Fatalf("expected archive insert failure, got %v", err)
	}
	if err := live.FindOne(ctx, match).Err(); err != nil {
		t.Fatal("failed archive removed active row", err)
	}
	if _, err := archive.DeleteOne(ctx, bson.M{"_id": saved.ID, "sentinel": true}); err != nil {
		t.Fatal(err)
	}
	// Existing rows can contain an older numeric owner ID. The removal actor
	// and the original owner are recorded separately on the archived row.
	if _, err := live.UpdateOne(ctx, match, bson.M{"$set": bson.M{"operatorUid": 77, "createDateTime": 1}}); err != nil {
		t.Fatal(err)
	}
	mutate("owner", "valid", user, nil)
	mutate("owner", "valid", user, rules.ErrBlockMissing)
	err = archive.FindOne(ctx, bson.M{"_id": saved.ID, "operatorUUID": "owner", "operatorUid": 77, "_operatorUUID_": "owner",
		"_operatorUid_": 5, "value": "target", "type": "block", "createDateTime": bson.M{"$gt": 1}}).Err()
	if err != nil {
		t.Fatal("archive did not preserve row identity/ownership", err)
	}

	runConcurrent := func(n int, work func(int) error, rejected error, successes int) {
		t.Helper()
		outcomes := make(chan error, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Go(func() { outcomes <- work(i) })
		}
		wg.Wait()
		close(outcomes)
		ok := 0
		for err := range outcomes {
			if err == nil {
				ok++
			} else if !errors.Is(err, rejected) {
				t.Fatal("unexpected concurrent outcome", err)
			}
		}
		if ok != successes {
			t.Fatalf("committed %d, want %d", ok, successes)
		}
	}
	keyword := rules.BlockMutation{Kind: rules.BlockKeyword, Value: "same", MaxBeforeInsert: 200}
	runConcurrent(6, func(int) error { return store.Write(ctx, "owner", "valid", keyword) }, rules.ErrBlockExists, 1)
	otherRemove := keyword
	otherRemove.Remove = true
	mutate("target", "other", otherRemove, rules.ErrBlockMissing)
	runConcurrent(8, func(i int) error {
		return store.Write(ctx, "owner", "valid", rules.BlockMutation{Kind: rules.BlockRegex, Value: fmt.Sprint(i), MaxBeforeInsert: 3})
	}, rules.ErrBlockQuota, 4)
	if count, err := live.CountDocuments(ctx, bson.M{"operatorUUID": "owner", "type": "regex"}); err != nil || count != 4 {
		t.Fatalf("concurrent quota count got %d, err %v", count, err)
	}
	if err := accounts.FindOne(ctx, bson.M{"UUID": "owner", "_blockWriteLock": "old"}).Err(); err != nil {
		t.Fatal("owner preimage not restored", err)
	}
	mutate("target", "other", keyword, nil)
	if err := accounts.FindOne(ctx, bson.M{"UUID": "target", "_blockWriteLock": bson.M{"$exists": false}}).Err(); err != nil {
		t.Fatal("transient owner lock remained", err)
	}
}

func TestAllBlockLimitsPermitOneInsertionAtEquality(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	native := mongoadapters.ForDatabase(db)
	accounts := principals.New(t, native)
	s := &mutation.Writer{Rules: &Blocks{DB: native}, Tx: native, Accounts: accounts, Locks: accounts}
	if _, err := db.Collection("user-auths").InsertMany(ctx, []bson.M{
		{"UUID": "owner", "uid": 1, "token": "live"},
		{"UUID": "target", "uid": 2}, {"UUID": "another", "uid": 3},
	}); err != nil {
		t.Fatal(err)
	}
	live := db.Collection("blocklists")
	for _, tc := range []struct {
		kind  rules.BlockKind
		limit int64
	}{{rules.BlockUser, 500}, {rules.BlockHide, 500}, {rules.BlockTag, 100}, {rules.BlockKeyword, 200}, {rules.BlockRegex, 3}} {
		t.Run(string(tc.kind), func(t *testing.T) {
			limit, ok := rules.Limit(tc.kind)
			if !ok || limit != tc.limit {
				t.Fatalf("configured limit for %s = %d", tc.kind, limit)
			}
			seed := make([]bson.M, tc.limit)
			for i := range seed {
				seed[i] = bson.M{"operatorUUID": "owner", "type": tc.kind, "value": fmt.Sprint(i)}
			}
			if _, err := live.InsertMany(ctx, seed); err != nil {
				t.Fatal(err)
			}
			m := rules.BlockMutation{Kind: tc.kind, Value: "10001", TargetUID: 2, MaxBeforeInsert: limit}
			if err := s.Write(ctx, "owner", "live", m); err != nil {
				t.Fatalf("insertion at equality: %v", err)
			}
			m.Value, m.TargetUID = "10002", 3
			if err := s.Write(ctx, "owner", "live", m); !errors.Is(err, rules.ErrBlockQuota) {
				t.Fatalf("insertion over limit: %v", err)
			}
			n, err := live.CountDocuments(ctx, bson.M{"operatorUUID": "owner", "type": tc.kind})
			if err != nil || n != tc.limit+1 {
				t.Fatalf("postcondition: count %d, error %v", n, err)
			}
		})
	}
}
