package persistence_test

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/mongo/indexrepair"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/mongo/video"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type reviewAccount struct{}

func (reviewAccount) ProfileAccount(ctx context.Context, s publication.Subject, token string) (string, int64, error) {
	if s.UID == nil || *s.UID != 6 || token != "current" || mongo.SessionFromContext(ctx) == nil {
		return "", 0, publication.ErrActor
	}
	return "reviewer", 6, nil
}
func (reviewAccount) LockSession(ctx context.Context, uuid, token string) (int64, func() error, error) {
	if mongo.SessionFromContext(ctx) == nil || uuid != "reviewer" || token != "current" {
		return 0, nil, publication.ErrActor
	}
	return 6, func() error { return nil }, nil
}
func (reviewAccount) HasUploader(ctx context.Context, uuid string) (bool, error) {
	return uuid != "" && mongo.SessionFromContext(ctx) != nil, nil
}

type scope struct{ mongoadapters.Database }

func (s scope) View(ctx context.Context) (transaction.View, error) {
	if session := mongo.SessionFromContext(ctx); session != nil && session.TransactionRunning() {
		return transaction.Active, nil
	}
	return transaction.Public, nil
}
func (s scope) RequireJoined(ctx context.Context) error {
	v, _ := s.View(ctx)
	if v != transaction.Active {
		return transaction.ErrNotJoined
	}
	return nil
}
func (s scope) OwnCommit(ctx context.Context, f func(context.Context) error) error {
	v, _ := s.View(ctx)
	if v == transaction.Active {
		return transaction.ErrAlreadyJoined
	}
	return s.Within(ctx, f)
}

type references struct{}

func (references) Attach(context.Context, string, string, string, string, string) error { return nil }
func (references) Mark(context.Context, string, string) error                           { return nil }
func writerFor(t *testing.T, db *mongo.Database) publication.Writer {
	t.Helper()
	a := mongoadapters.ForDatabase(db)
	boundary := scope{a}
	ledger := indexrepair.New(a, indexrepair.Defaults())
	if err := ledger.PrepareStorage(t.Context()); err != nil {
		t.Fatal(err)
	}
	ids, err := entropy.NewEmbeddedSequence(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return publication.Writer{Records: persistence.Writer{DB: a}, Boundary: boundary, Accounts: reviewAccount{}, Locks: reviewAccount{}, Profiles: reviewAccount{}, References: references{}, IDs: ids, Intents: indexrepair.Review{Ledger: ledger, Boundary: boundary}}
}

// Report a lost reply after the real final business transaction committed.
type unknownCommit struct {
	transaction.Boundary
	calls  int
	cancel context.CancelFunc
}

func (u *unknownCommit) OwnCommit(ctx context.Context, fn func(context.Context) error) error {
	if err := u.Boundary.OwnCommit(ctx, fn); err != nil {
		return err
	}
	u.calls++
	if u.calls == 2 {
		u.cancel()
		return transaction.ErrCommitUnknown
	}
	return nil
}

type upstream struct {
	server     *httptest.Server
	client     *http.Client
	mu         sync.Mutex
	actions    []string
	published  bool
	deadlines  []time.Duration
	operations []operation.Info
	applied    func(*http.Request)
	requests   int
}

func (u *upstream) Enabled() bool { return true }
func (u *upstream) Publish(ctx context.Context, doc publication.Projection) error {
	if doc.VideoID != 7 || string(doc.Title) != `"song"` || doc.Description != nil || doc.Category != nil || doc.Tags != nil {
		return errors.New("unexpected index document")
	}
	return u.send(ctx, http.MethodPut)
}
func (u *upstream) Delete(ctx context.Context, id int64) error {
	if id != 7 {
		return errors.New("unexpected deletion")
	}
	return u.send(ctx, http.MethodDelete)
}
func (u *upstream) send(ctx context.Context, method string) error {
	deadline, ok := ctx.Deadline()
	remaining := time.Duration(0)
	if ok {
		remaining = time.Until(deadline)
	}
	u.mu.Lock()
	u.deadlines = append(u.deadlines, remaining)
	info, _ := operation.From(ctx)
	u.operations = append(u.operations, info)
	u.mu.Unlock()
	req, err := http.NewRequestWithContext(ctx, method, u.server.URL, nil)
	if err != nil {
		return err
	}
	resp, err := u.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(resp.Body).Decode(&struct {
		Acknowledged bool `json:"acknowledged"`
	}{})
}
func (u *upstream) serve(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	u.actions = append(u.actions, r.Method)
	u.published = r.Method == http.MethodPut
	u.requests++
	first := u.requests == 1
	u.mu.Unlock()
	if first && u.applied != nil {
		u.applied(r)
	}
	_, _ = io.WriteString(w, `{"acknowledged":true}`)
}

func TestIndexReconciliationUsesRealPrimaryAfterAppliedOrUnknownOperations(t *testing.T) {
	for _, tc := range []struct {
		name                string
		remove              bool
		fault               string
		want                []string
		published, archived bool
	}{
		{"apply then timeout", false, "timeout", []string{"PUT", "DELETE"}, false, false},
		{"delete then timeout", true, "timeout", []string{"DELETE", "PUT"}, true, false},
		{"cancel after put", false, "cancel", []string{"PUT", "DELETE"}, false, false},
		{"commit acknowledgement lost after approval", false, "commit", []string{"PUT", "PUT"}, true, false},
		{"commit acknowledgement lost after deletion", true, "commit", []string{"DELETE", "DELETE"}, false, true},
		{"in-flight work drains once", false, "drain", []string{"PUT"}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parent, db := mongotest.MongoDatabase(t, 30*time.Second)
			cause := operation.Info{Owner: "video-management", Name: "POST /video/pending/approved", CorrelationID: operation.NewCorrelationID(), TraceLink: "test-link"}
			if tc.remove {
				cause.Name = "DELETE /video/delete"
			}
			ctx, cancel := context.WithCancel(operation.With(parent, cause))
			defer cancel()
			adapters := mongoadapters.ForDatabase(db)
			if err := persistence.EnsureIndexes(ctx, db, adapters); err != nil {
				t.Fatal(err)
			}
			oid := bson.NewObjectID()
			before := bson.M{"_id": oid, "videoId": 7, "uploaderUUID": "owner", "title": "song", "pendingReview": !tc.remove, "preserved": "source"}
			if _, err := db.Collection("videos").InsertOne(ctx, before); err != nil {
				t.Fatal(err)
			}
			writes := writerFor(t, db)
			if tc.fault == "commit" {
				writes.Boundary = &unknownCommit{Boundary: writes.Boundary, cancel: cancel}
			}
			u := &upstream{published: tc.remove}
			u.server = httptest.NewServer(http.HandlerFunc(u.serve))
			defer u.server.Close()
			u.client = u.server.Client()
			entered := make(chan struct{})
			release := make(chan struct{})
			switch tc.fault {
			case "timeout":
				u.client.Timeout = 150 * time.Millisecond
				u.applied = func(r *http.Request) { <-r.Context().Done() }
			case "cancel":
				u.applied = func(r *http.Request) { cancel(); <-r.Context().Done() }
			case "drain":
				u.applied = func(r *http.Request) {
					close(entered)
					select {
					case <-release:
					case <-r.Context().Done():
					}
				}
			}
			svc := publication.Service{Writes: writes, Index: u, Log: slog.New(slog.DiscardHandler)}
			done := make(chan publication.ReviewResult, 1)
			go func() { done <- svc.Review(ctx, 6, "current", 7, tc.remove) }()
			if tc.fault == "drain" {
				select {
				case <-entered:
				case <-parent.Done():
					t.Fatal(parent.Err())
				}
				err := db.Collection("videos").FindOne(parent, bson.M{"_id": oid, "pendingReview": true, "_reviewIndexLock": bson.M{"$exists": false}}).Err()
				close(release)
				if err != nil {
					t.Fatalf("uncommitted review was externally visible: %v", err)
				}
			}
			var reply publication.ReviewResult
			select {
			case reply = <-done:
			case <-parent.Done():
				t.Fatal(parent.Err())
			}
			if (reply.State == publication.Reviewed) != (tc.fault == "drain") {
				t.Fatalf("response %+v", reply)
			}
			wantDecision := audit.Failed
			switch tc.fault {
			case "commit":
				wantDecision = audit.Unconfirmed
			case "drain":
				wantDecision = audit.Succeeded
			}
			if reply.Decision != wantDecision {
				t.Fatalf("got %s, want %s after transaction and compensation", reply.Decision, wantDecision)
			}
			live := db.Collection("videos")
			archive := db.Collection("removed-videos")
			liveN, err := live.CountDocuments(parent, bson.M{"_id": oid, "pendingReview": !tc.published, "_reviewIndexLock": bson.M{"$exists": false}})
			if err != nil {
				t.Fatal(err)
			}
			archived, err := archive.CountDocuments(parent, bson.M{"_id": oid, "_operatorUid_": 6, "_operatorUUID_": "reviewer", "preserved": "source", "_reviewIndexLock": bson.M{"$exists": false}})
			if err != nil {
				t.Fatal(err)
			}
			if (liveN == 1) == tc.archived || (archived == 1) != tc.archived {
				t.Fatalf("live=%d archive=%d", liveN, archived)
			}
			if tc.archived {
				n, err := live.CountDocuments(parent, bson.M{"_id": oid})
				if n != 0 || err != nil {
					t.Fatal(n, err)
				}
			}
			u.mu.Lock()
			defer u.mu.Unlock()
			if u.published != tc.published || !slices.Equal(u.actions, tc.want) {
				t.Fatal(u.actions, u.published)
			}
			for _, info := range u.operations {
				if info != cause {
					t.Fatal("upstream operation lost the originating route or causal link")
				}
			}
			if len(u.actions) == 2 {
				remaining := u.deadlines[1]
				if remaining <= 0 || remaining > 3*time.Second {
					t.Fatalf("unexpected reconciliation deadline: %s", remaining)
				}
			}
			t.Logf("index evidence: calls=%v public=%t archive=%t responseSuccess=%t", u.actions, u.published, tc.archived, (reply.State == publication.Reviewed))
		})
	}
}
