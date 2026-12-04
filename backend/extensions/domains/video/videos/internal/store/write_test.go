package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type transactionAccount struct{}

func (transactionAccount) ProfileAccount(ctx context.Context, s Subject, token string) (string, int64, error) {
	if mongo.SessionFromContext(ctx) == nil {
		return "", 0, errors.New("account validation outside transaction")
	}
	if s.UID == nil || *s.UID != 6 || s.UUID != "" || token != "current" {
		return "", 0, mongo.ErrNoDocuments
	}
	return "author", 6, nil
}
func (transactionAccount) CheckUploader(ctx context.Context, uuid string) error {
	if mongo.SessionFromContext(ctx) == nil {
		return errors.New("author validation outside transaction")
	}
	if uuid != "author" {
		return mongo.ErrNoDocuments
	}
	return nil
}

type uploaderCheckFunc func(context.Context, string) error

func (check uploaderCheckFunc) CheckUploader(ctx context.Context, uuid string) error {
	return check(ctx, uuid)
}
func writer(db *mongo.Database) Writer {
	adapters := mongoadapters.ForDatabase(db)
	return Writer{IDs: VideoIDs{DB: adapters.Connection()}, DB: adapters.Connection(), Docs: adapters, Tx: adapters, Accounts: transactionAccount{}, Profiles: transactionAccount{}}
}

type allocateID func(context.Context) (int64, error)

func (allocate allocateID) AllocateVideoID(ctx context.Context) (int64, error) { return allocate(ctx) }

func TestReplacementIDSourceRunsInsideSubmission(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	w := writer(db)
	for _, id := range []int64{42, 0, maxVideoID + 1, 71} {
		calls := 0
		w.IDs = allocateID(func(tx context.Context) (int64, error) {
			calls++
			session := mongo.SessionFromContext(tx)
			if session == nil || !session.TransactionRunning() || session.Client() != db.Client() {
				t.Fatal("ID source escaped the caller transaction")
			}
			return id, nil
		})
		got, err := w.SaveVideoUpload(ctx, 6, "current", publication.Submission{Title: "replacement"})
		if calls != 1 || (id == 71 && (got != id || err != nil)) || (id != 71 && !errors.Is(err, publication.ErrVideoID)) {
			t.Fatal(id, got, calls, err)
		}
	}
	if n, err := db.Collection("videos").CountDocuments(ctx, bson.M{}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestSequenceRestoresFromBothCollectionsAndRollsBackFailedUpload(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	w := writer(db)
	live := db.Collection("videos")
	archives := db.Collection("removed-videos")
	if _, err := live.InsertOne(ctx, bson.M{"videoId": 4}); err != nil {
		t.Fatal(err)
	}
	if _, err := archives.InsertOne(ctx, bson.M{"videoId": 8}); err != nil {
		t.Fatal(err)
	}
	if err := EnsureIndexes(ctx, db, mongoadapters.Adapters()); err != nil {
		t.Fatal(err)
	}
	request := publication.Submission{Title: "new"}
	if _, err := w.SaveVideoUpload(ctx, 6, "stale", request); !errors.Is(err, publication.ErrActor) {
		t.Fatal(err)
	}
	if id, err := w.SaveVideoUpload(ctx, 6, "current", request); err != nil || id != 10 {
		t.Fatal(id, err)
	}
	if _, err := live.InsertOne(ctx, bson.M{"videoId": 11}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.SaveVideoUpload(ctx, 6, "current", request); !mongo.IsDuplicateKeyError(err) {
		t.Fatal(err)
	}
	if err := db.Collection("sequence-values").FindOne(ctx, bson.M{"_id": "video", "sequenceValue": 10}).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := live.DeleteOne(ctx, bson.M{"videoId": 11}); err != nil {
		t.Fatal(err)
	}
	type result struct {
		id  int64
		err error
	}
	results := make(chan result, 4)
	for range 4 {
		go func() { id, err := w.SaveVideoUpload(ctx, 6, "current", request); results <- result{id, err} }()
	}
	seen := map[int64]bool{}
	for range 4 {
		got := <-results
		if got.err != nil || got.id < 11 || got.id > 14 || seen[got.id] {
			t.Fatal(got)
		}
		seen[got.id] = true
	}
	// The old embedding continues from the same stored sequence.
	for _, skip := range []int64{42, 233, 404, 2233, 10388, 10492, 114514} {
		_, err := db.Collection("sequence-values").UpdateOne(ctx, bson.M{"_id": "video"}, bson.M{"$set": bson.M{"sequenceValue": skip - 1}})
		if err != nil {
			t.Fatal(err)
		}
		if id, err := w.SaveVideoUpload(ctx, 6, "current", request); err != nil || id != skip+1 {
			t.Fatalf("reserved %d: %d %v", skip, id, err)
		}
	}
	if _, err := db.Collection("sequence-values").UpdateOne(ctx, bson.M{"_id": "video"}, bson.M{"$set": bson.M{"sequenceValue": maxVideoID}}); err != nil {
		t.Fatal(err)
	}
	if err := EnsureIndexes(ctx, db, mongoadapters.Adapters()); err != nil {
		t.Fatal(err)
	}
	if _, err := w.SaveVideoUpload(ctx, 6, "current", request); !errors.Is(err, publication.ErrVideoID) {
		t.Fatal(err)
	}
	if err := db.Collection("sequence-values").FindOne(ctx, bson.M{"_id": "video", "sequenceValue": maxVideoID}).Err(); err != nil {
		t.Fatal(err)
	}
	t.Logf("sequence evidence: 8 restored, 10 allocated, all 8 reserved IDs bypassed, %d unique concurrent claims in [11,14], duplicate and upper-bound rollback verified", len(seen))
}

func TestReviewLockAndArchiveAreAtomicAcrossTransactions(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	w := writer(db)
	live := db.Collection("videos")
	archives := db.Collection("removed-videos")
	if err := EnsureIndexes(ctx, db, mongoadapters.Adapters()); err != nil {
		t.Fatal(err)
	}
	original := bson.NewObjectID()
	if _, err := live.InsertOne(ctx, bson.M{"_id": original, "videoId": 10, "uploaderUUID": "author", "pendingReview": true, "_reviewIndexLock": nil, "originalAuthor": "source", "extra": bson.M{"originalLink": "link"}}); err != nil {
		t.Fatal(err)
	}
	approve := func(ctx context.Context) error {
		v, err := w.LockVideo(ctx, 10, false)
		if err != nil {
			return err
		}
		if err = v.Approve(ctx); err != nil {
			return err
		}
		return v.RestoreLock(ctx)
	}
	remove := func(ctx context.Context) error {
		v, err := w.LockVideo(ctx, 10, true)
		if err != nil {
			return err
		}
		checked := false
		archiveWriter := w
		archiveWriter.Profiles = uploaderCheckFunc(func(ctx context.Context, uuid string) error {
			err := w.Profiles.CheckUploader(ctx, uuid)
			checked = err == nil
			return err
		})
		return archiveWriter.Archive(ctx, v, 6, "operator", func() time.Time {
			if !checked {
				t.Fatal("sampled archive time before uploader validation")
			}
			return time.UnixMilli(100)
		})
	}
	if err := w.Tx.Within(ctx, remove); !errors.Is(err, api.ErrNotFound) {
		t.Fatalf("pending removal %v", err)
	}
	if err := w.Tx.Within(ctx, approve); err != nil {
		t.Fatal(err)
	}
	if err := live.FindOne(ctx, bson.M{"_id": original, "pendingReview": false, "_publicDetailRevision": int64(1), "_reviewIndexLock": bson.M{"$type": 10}}).Err(); err != nil {
		t.Fatal("original null lock lost", err)
	}
	if _, err := archives.InsertOne(ctx, bson.M{"videoId": 10}); err != nil {
		t.Fatal(err)
	}
	if err := w.Tx.Within(ctx, remove); !errors.Is(err, publication.ErrArchive) {
		t.Fatal(err)
	}
	if err := live.FindOne(ctx, bson.M{"_id": original, "pendingReview": false, "_publicDetailRevision": int64(1), "_reviewIndexLock": bson.M{"$type": 10}}).Err(); err != nil {
		t.Fatal("duplicate archive changed live row", err)
	}
	if _, err := archives.DeleteOne(ctx, bson.M{"videoId": 10}); err != nil {
		t.Fatal(err)
	}
	review := make(chan error, 1)
	go func() { review <- w.Tx.Within(ctx, approve) }()
	if err := w.Tx.Within(ctx, remove); err != nil {
		t.Fatal(err)
	}
	reviewErr := <-review
	if reviewErr != nil && !errors.Is(reviewErr, api.ErrNotFound) {
		t.Fatal(reviewErr)
	}
	if err := live.FindOne(ctx, bson.M{"_id": original}).Err(); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatal(err)
	}
	want := bson.M{"_id": original, "videoId": 10, "pendingReview": false, "_reviewIndexLock": bson.M{"$type": 10}, "_operatorUid_": 6, "_operatorUUID_": "operator", "editDateTime": 100, "extra.originalLink": "link", "originalAuthor": "source"}
	if err := archives.FindOne(ctx, want).Err(); err != nil {
		t.Fatal("full BSON and identity not retained", err)
	}
	t.Logf("archive evidence: approved before removal=%t, live record absent, original BSON identity and nested fields retained, null lock restored, archive collision rolled back", reviewErr == nil)
}
