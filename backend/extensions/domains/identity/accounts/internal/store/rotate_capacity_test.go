package store_test

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/event"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestHintRotationBoundedBatchesAndCancellation(t *testing.T) {
	const n = 401
	type sample struct {
		reads, more, commits int
		updates              []int
		find                 bson.D
	}
	type mark struct{}
	monitor := &event.CommandMonitor{Started: func(ctx context.Context, e *event.CommandStartedEvent) {
		s, _ := ctx.Value(mark{}).(*sample)
		if s == nil {
			return
		}
		switch e.CommandName {
		case "find":
			s.reads++
			var cmd bson.D
			if err := bson.Unmarshal(e.Command, &cmd); err != nil {
				t.Error(err)
				return
			}
			for _, v := range cmd {
				switch v.Key {
				case "find", "filter", "sort", "projection":
					s.find = append(s.find, v)
				case "batchSize":
					if v.Value != int32(200) {
						t.Error("unbounded read batch")
					}
				case "hint":
					t.Error("forced index name")
				}
			}
		case "getMore":
			s.more++
		case "update":
			rows, err := e.Command.Lookup("updates").Array().Values()
			if err != nil {
				t.Error(err)
			}
			s.updates = append(s.updates, len(rows))
		case "commitTransaction":
			s.commits++
		}
	}}
	ctx, db := mongotest.MongoDatabaseWithMonitor(t, 30*time.Second, monitor)
	adapter := mongoadapters.ForDatabase(db)
	repo := store.New(adapter.Connection(), adapter)
	coll := db.Collection("user-auths")
	rows := make([]bson.M, n)
	for i := range rows {
		rows[i] = bson.M{"_id": int64(i), "userDataBootstrapHint": "original", "editDateTime": int64(1), "preserve": true}
	}
	// Existing databases can have several legal BSON _id types in the same collection.
	rows[1]["_id"] = "legacy"
	rows[2]["_id"] = bson.D{{Key: "part", Value: 123}, {Key: "nested", Value: bson.D{{Key: "key", Value: "value"}}}}
	rows[3]["_id"] = bson.Binary{Subtype: 0, Data: []byte{1, 2, 3}}
	if _, err := coll.InsertMany(ctx, rows); err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	defer cancel()
	calls := 0
	got, err := repo.RotateHintsWith(canceled, func() (string, error) {
		calls++
		if calls == 201 {
			cancel()
		}
		return "new", nil
	}, nil)
	if got != 0 || !errors.Is(err, context.Canceled) || calls != 201 {
		t.Fatalf("cancellation: count=%d entropy=%d error=%v", got, calls, err)
	}
	unchanged, err := coll.CountDocuments(ctx, bson.M{"userDataBootstrapHint": "original", "editDateTime": int64(1), "preserve": true})
	if err != nil || unchanged != n {
		t.Fatal("cancellation committed a prefix")
	}
	s := new(sample)
	now := fixedWall{time.UnixMilli(11)}
	got, err = repo.RotateHintsWith(context.WithValue(ctx, mark{}, s), func() (string, error) { return "different", nil }, now)
	if err != nil || got != n || s.reads != 1 || s.more != 2 || s.commits != 1 || len(s.updates) != 3 || s.updates[0] != 200 || s.updates[1] != 200 || s.updates[2] != 1 {
		t.Fatalf("work changed: rows=%d find=%d more=%d batches=%v commit=%d err=%v", got, s.reads, s.more, s.updates, s.commits, err)
	}
	var result struct {
		Stats struct {
			Docs int64 `bson:"totalDocsExamined"`
			Keys int64 `bson:"totalKeysExamined"`
			N    int64 `bson:"nReturned"`
		} `bson:"executionStats"`
	}
	if err := db.RunCommand(ctx, bson.D{{Key: "explain", Value: s.find}, {Key: "verbosity", Value: "executionStats"}}).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.Stats.N != n || result.Stats.Docs != 0 || result.Stats.Keys != n {
		t.Fatalf("cursor work regressed: rows=%d docs=%d keys=%d", result.Stats.N, result.Stats.Docs, result.Stats.Keys)
	}
	changed, err := coll.CountDocuments(ctx, bson.M{"userDataBootstrapHint": "different", "editDateTime": int64(11), "preserve": true})
	if err != nil || changed != n {
		t.Fatal("heterogeneous identifiers were not all updated")
	}
}

func TestHintRotationUsesCollectionFindAndUpdateOnly(t *testing.T) {
	rs := mongotest.StartAuthReplica(t)
	ctx := rs.Context
	const name = "rotation_access"
	db := rs.Admin.Database(name)
	run := func(cmd bson.D) {
		t.Helper()
		if err := db.RunCommand(ctx, cmd).Err(); err != nil {
			t.Fatalf("isolated setup command %s failed", cmd[0].Key)
		}
	}
	run(bson.D{{Key: "createRole", Value: "rotate"}, {Key: "privileges", Value: bson.A{bson.M{"resource": bson.M{"db": name, "collection": "user-auths"}, "actions": bson.A{"find", "update"}}}}, {Key: "roles", Value: bson.A{}}})
	const n = 201
	rows := make([]bson.M, n)
	for i := range rows {
		rows[i] = bson.M{"_id": i, "userDataBootstrapHint": "original", "editDateTime": int64(1)}
	}
	if _, err := db.Collection("user-auths").InsertMany(ctx, rows); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		user, role string
		allowed    bool
	}{{"viewer", "read", false}, {"updater", "rotate", true}} {
		pwd := rand.Text()
		run(bson.D{{Key: "createUser", Value: tc.user}, {Key: "pwd", Value: pwd}, {Key: "roles", Value: bson.A{bson.M{"role": tc.role, "db": name}}}})
		a := mongoadapters.ForDatabase(rs.Client(t, name, tc.user, pwd).Database(name))
		repo := store.New(a.Connection(), a)
		got, err := repo.RotateHintsWith(ctx, func() (string, error) { return "updated", nil }, fixedWall{time.UnixMilli(3)})
		if !tc.allowed {
			var server mongo.ServerError
			if got != 0 || !errors.As(err, &server) || !server.HasErrorCode(13) {
				t.Fatal("read-only role did not return zero and permission denied")
			}
			count, e := db.Collection("user-auths").CountDocuments(ctx, bson.M{"userDataBootstrapHint": "original", "editDateTime": int64(1)})
			if e != nil || count != n {
				t.Fatal("read-only user changed an account")
			}
		} else if err != nil || got != n {
			t.Fatalf("collection-scoped find/update failed: count=%d", got)
		}
	}
}
