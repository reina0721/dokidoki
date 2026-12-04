package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/discussion"

	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type sender struct {
	missing bool
	db      *mongo.Database
	err     error
}

func (s sender) CommentSender(ctx context.Context, uid int64) (map[string]any, error) {
	session := mongo.SessionFromContext(ctx)
	if session == nil || !session.TransactionRunning() || session.Client() != s.db.Client() {
		return nil, errors.New("sender escaped the caller transaction")
	}
	if s.missing {
		return nil, nil
	}
	return map[string]any{"_id": uid, "username": "author"}, s.err
}

func TestFloorRecoveryAndArchiveRollbackUseTheCallerTransaction(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	a := mongoadapters.ForDatabase(db)
	s := discussion.Writes{Records: Discussion{DB: a, Tx: a, Adapter: a}, Transactions: a, Profiles: sender{db: db}}
	if err := Ensure(ctx, db, a); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("removed-video-comments").InsertOne(ctx, bson.M{"videoId": 11, "commentIndex": 7, "commentRoute": "11.7"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("video-comments").InsertOne(ctx, bson.M{"videoId": 11, "commentIndex": 4, "commentRoute": "11.4"}); err != nil {
		t.Fatal(err)
	}

	for _, absent := range []sender{{db: db, err: transaction.ErrNotFound}, {db: db, missing: true}} {
		s.Profiles = absent
		if _, err := s.Publish(ctx, "author", 4, 11, "undo"); !errors.Is(err, api.ErrCommentSender) {
			t.Fatal(err)
		}
		if err := db.Collection("sequence-values").FindOne(ctx, bson.M{"_id": "KVID-11"}).Err(); !errors.Is(err, mongo.ErrNoDocuments) {
			t.Fatal(err)
		}
		if count, err := db.Collection("video-comments").CountDocuments(ctx, bson.M{"text": "undo"}); err != nil || count != 0 {
			t.Fatal("unresolved profile committed comment", count, err)
		}
	}
	s.Profiles = sender{db: db}
	type result struct {
		floor int64
		err   error
	}
	start := make(chan struct{})
	results := make(chan result, 4)
	for range 4 {
		go func() {
			<-start
			row, err := s.Publish(ctx, "author", 4, 11, "write")
			var n int64
			_ = json.Unmarshal(row.Index, &n)
			results <- result{n, err}
		}()
	}
	close(start)
	var floors []int
	for range 4 {
		r := <-results
		if r.err != nil {
			t.Fatal(r.err)
		}
		floors = append(floors, int(r.floor))
	}
	sort.Ints(floors)
	for i, n := range floors {
		if n != 8+i {
			t.Fatal("unexpected floors", floors)
		}
	}
	if err := s.RemoveComment(ctx, "foreign", 8, 11, "11.8", false); !errors.Is(err, api.ErrCommentOwner) {
		t.Fatal(err)
	}
	if _, err := db.Collection("removed-video-comments").InsertOne(ctx, bson.M{"videoId": 11, "commentRoute": "11.8"}); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveComment(ctx, "admin", 9, 11, "11.8", true); !mongo.IsDuplicateKeyError(err) {
		t.Fatal(err)
	}
	if err := db.Collection("video-comments").FindOne(ctx, bson.M{"commentRoute": "11.8"}).Err(); err != nil {
		t.Fatal("archive collision deleted live row", err)
	}
	if _, err := db.Collection("removed-video-comments").DeleteOne(ctx, bson.M{"commentRoute": "11.8"}); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveComment(ctx, "admin", 9, 11, "11.8", true); err != nil {
		t.Fatal(err)
	}
	if err := db.Collection("removed-video-comments").FindOne(ctx, bson.M{"commentRoute": "11.8", "_operatorUUID_": "admin", "_operatorUid_": 9}).Err(); err != nil {
		t.Fatal(err)
	}
}

func TestCommentVotesReviseLegacyRowsAndReconcileBothDirections(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	a := mongoadapters.ForDatabase(db)
	s := Discussion{DB: a, Tx: a}
	id, err := bson.ObjectIDFromHex("abcdefabcdefabcdefabcdef")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Collection("video-comments").InsertOne(ctx, bson.M{"_id": id, "videoId": 5, "upvoteCount": 8}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"video-comment-upvotes", "video-comment-downvotes"} {
		rows := []any{bson.M{"videoId": 5, "commentId": strings.ToUpper(id.Hex()), "uid": 7, "UUID": "viewer", "invalidFlag": false, "deleteFlag": false},
			bson.M{"videoId": 5, "commentId": id.Hex(), "uid": 7, "UUID": "viewer", "invalidFlag": false, "deleteFlag": false},
			bson.M{"videoId": 5, "commentId": id.Hex(), "uid": 9, "invalidFlag": false, "deleteFlag": true}}
		if _, err := db.Collection(name).InsertMany(ctx, rows); err != nil {
			t.Fatal(err)
		}
	}
	if changed, err := s.Vote(ctx, 5, 7, "viewer", id.Hex(), false, true); changed || err != nil {
		t.Fatal(changed, err)
	}
	if err := db.Collection("video-comments").FindOne(ctx, bson.M{"_id": id, "voteRevision": 1, "upvoteCount": 1, "downvoteCount": 0}).Err(); err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	start := make(chan struct{})
	done := make(chan error, 8)
	for i := range 8 {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			_, err := s.Vote(ctx, 5, 7, "viewer", id.Hex(), i%2 == 0, true)
			done <- err
		}()
	}
	close(start)
	group.Wait()
	close(done)
	for err := range done {
		if err != nil {
			t.Fatal(err)
		}
	}
	match := bson.M{"videoId": 5, "commentId": id.Hex(), "invalidFlag": false, "deleteFlag": false}
	up, err := db.Collection("video-comment-upvotes").CountDocuments(ctx, match)
	if err != nil {
		t.Fatal(err)
	}
	down, err := db.Collection("video-comment-downvotes").CountDocuments(ctx, match)
	if err != nil || up+down != 1 {
		t.Fatal(up, down, err)
	}
	if err := db.Collection("video-comments").FindOne(ctx, bson.M{"_id": id, "voteRevision": 9, "upvoteCount": up, "downvoteCount": down}).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Vote(ctx, 6, 7, "viewer", id.Hex(), false, true); !errors.Is(err, api.ErrCommentNotFound) {
		t.Fatal(err)
	}
}
