package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/contentpolicy"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/guardtest"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/wiretest"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/event"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type sessionDecision struct {
	valid bool
	err   error
}
type sessionSequence struct {
	guardtest.Identity
	steps []sessionDecision
	calls int
}
type viewerSubject = struct {
	UUID string
	UID  *int64
}

func (p *sessionSequence) ValidSession(_ context.Context, _ viewerSubject, _ string) (bool, error) {
	step := p.steps[p.calls]
	p.calls++
	return step.valid, step.err
}
func (*sessionSequence) HintUUID(context.Context, int64, string) (string, error) {
	panic("unexpected hint lookup")
}
func (*sessionSequence) ProfileAccount(context.Context, viewerSubject, string) (string, int64, error) {
	panic("unexpected profile lookup")
}

type listRoute struct{ http.Handler }

func (s *listRoute) AddRoute(r transport.Route) error {
	if r.Method == http.MethodGet && r.Path == "/video/comment" {
		s.Handler = r.Handle
	}
	return nil
}

// Exercise the registered GET handler, list reader, and personalized filter.
// Count only reads on this fixture's rule and comment collections.
func TestCommentListHandlesVisibilityProofErrorsBeforeReading(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	if _, err := db.Collection("video-comments").InsertOne(ctx, bson.M{"videoId": int64(7), "commentIndex": 1, "text": "sample", "UUID": "author"}); err != nil {
		t.Fatal(err)
	}
	var rulesRead, aggregates atomic.Int32
	monitor := &event.CommandMonitor{Started: func(_ context.Context, e *event.CommandStartedEvent) {
		if e.DatabaseName != db.Name() {
			return
		}
		switch e.CommandName {
		case "find":
			if coll, ok := e.Command.Lookup("find").StringValueOK(); ok && coll == "blocklists" {
				rulesRead.Add(1)
			}
		case "aggregate":
			if coll, ok := e.Command.Lookup("aggregate").StringValueOK(); ok && coll == "video-comments" {
				aggregates.Add(1)
			}
		}
	}}
	client, err := mongo.Connect(options.Client().ApplyURI(os.Getenv("DOKIDOKI_TEST_MONGODB_URI")).SetMonitor(monitor))
	if err != nil {
		t.Fatal("unable to connect to test replica")
	}
	defer client.Disconnect(ctx)
	source := mongoadapters.ForDatabase(client.Database(db.Name()))
	success := sessionDecision{valid: true}
	failure := errors.New("session provider unavailable")
	for _, tc := range []struct {
		name                  string
		steps                 []sessionDecision
		ok                    bool
		msg                   string
		ruleReads, aggregates int32
	}{
		{"anonymous", nil, true, "获取视频评论列表成功", 0, 2},
		{"valid", []sessionDecision{success, success}, true, "获取视频评论列表成功", 1, 2},
		{"first check rejects", []sessionDecision{{}}, false, "获取视频评论列表失败，用户校验未通过", 0, 0},
		{"second check reports an error", []sessionDecision{success, {err: failure}}, false, "获取视频评论列表失败，查询数据失败", 0, 0},
		{"second check cannot confirm its verdict", []sessionDecision{success, {valid: true, err: failure}}, false, "获取视频评论列表失败，查询数据失败", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checks := &sessionSequence{steps: tc.steps}
			view := contentpolicy.New(t, contentpolicy.Inputs{Connection: source.Connection(), Accounts: checks})
			reader, err := comments.BindPage(comments.PageInputs{Connection: source.Connection(), Blocking: view})
			if err != nil {
				t.Fatal(err)
			}
			routes := new(listRoute)
			err = comments.RegisterStoreHTTP(comments.RouteInputs{Routes: routes, Accounts: checks, Page: reader, Guard: guardtest.Auth(t, checks), Cookies: guardtest.Cookies(t), JSON: wiretest.JSON(t)})
			if err != nil || routes.Handler == nil {
				t.Fatal("missing comment route", err)
			}
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/video/comment?videoId=7", nil)
			if len(tc.steps) > 0 {
				req.AddCookie(&http.Cookie{Name: "uuid", Value: "viewer"})
				req.AddCookie(&http.Cookie{Name: "token", Value: "fixture"})
			}
			rec := httptest.NewRecorder()
			beforeRules, beforeAggregates := rulesRead.Load(), aggregates.Load()
			routes.ServeHTTP(rec, req)
			var got struct {
				Success *bool             `json:"success"`
				Message string            `json:"message"`
				Count   *int64            `json:"videoCommentCount"`
				List    []json.RawMessage `json:"videoCommentList"`
			}
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Success == nil || *got.Success != tc.ok || got.Message != tc.msg || got.Count == nil || got.List == nil {
				t.Fatal("unexpected response envelope", rec.Code)
			}
			wantCount := int64(0)
			if tc.ok {
				wantCount = 1
			}
			if *got.Count != wantCount || int64(len(got.List)) != wantCount {
				t.Fatal("unexpected count or list")
			}
			if checks.calls != len(tc.steps) || rulesRead.Load()-beforeRules != tc.ruleReads || aggregates.Load()-beforeAggregates != tc.aggregates {
				t.Fatalf("observed proof/rule/comment calls %d/%d/%d", checks.calls, rulesRead.Load()-beforeRules, aggregates.Load()-beforeAggregates)
			}
		})
	}
}
