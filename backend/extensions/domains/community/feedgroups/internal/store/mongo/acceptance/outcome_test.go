package acceptance

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/records"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/review"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/store/mongo"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/wiretest"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type approved struct{}

func (approved) Protect(_ bool, _ func(http.ResponseWriter), prepare func(http.ResponseWriter, *http.Request, httpapi.Subject) (func(), bool)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if act, ok := prepare(w, r, httpapi.Subject{UUID: "moderator"}); ok {
			act()
		}
	}
}

type routes map[string]transport.Route

type groupAudit func(context.Context, audit.Event) error

func (f groupAudit) Record(ctx context.Context, e audit.Event) error { return f(ctx, e) }

func (rs routes) AddRoute(r transport.Route) error { rs[r.Path] = r; return nil }

func TestManagementWriteOutcomesFollowMongoAcknowledgement(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	group := db.Collection("feed-groups")
	key := bson.M{"feedGroupUuid": "reviewed"}
	if _, err := group.InsertOne(ctx, bson.M{"feedGroupUuid": "reviewed", "feedGroupCreatorUuid": "owner", "isUpdatedAfterReview": true}); err != nil {
		t.Fatal(err)
	}
	var events []audit.Event
	var correlation string
	source := mongoadapters.ForDatabase(db)
	commands := review.Commands{Store: records.Repository{Store: &store.FeedGroups{Database: source, Tx: source, Boundary: joinedSession{}}, References: groupReferences{}}, Audit: groupAudit(func(ctx context.Context, e audit.Event) error {
		info, _ := operation.From(ctx)
		if info.CorrelationID != correlation || e.Actor != audit.UUID("moderator") || e.Object != audit.Ref("group", "reviewed") {
			t.Fatal("group audit did not retain the verified actor, submitted object and request")
		}
		events = append(events, e)
		return audit.ErrUnconfirmed
	})}
	registry := routes{}
	if err := (httpapi.Handler{Guard: approved{}, JSON: wiretest.JSON(t), Review: commands.Change}).Register(registry); err != nil {
		t.Fatal(err)
	}
	check := func(base context.Context, action httpapi.FeedGroupAction, message string, want transport.Result, auditOutcome audit.Outcome) {
		t.Helper()
		path := "/feed/" + string(action)
		r := registry[path]
		events = nil
		correlation = operation.NewCorrelationID()
		op := transport.BeginRequest(base, operation.Info{CorrelationID: correlation})
		req := httptest.NewRequestWithContext(op, r.Method, path, strings.NewReader(`{"feedGroupUuid":"reviewed"}`))
		w := httptest.NewRecorder()
		r.Handle.ServeHTTP(w, req)
		var reply map[string]any
		got, _ := transport.RequestResult(op)
		if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil || w.Code != 200 || len(reply) != 2 || reply["success"] != false || reply["message"] != message || got != want {
			t.Fatalf("action %s returned status %d, outcome %v, fields %v", action, w.Code, got, reply)
		}
		if auditOutcome == "" {
			if len(events) != 0 {
				t.Fatal("ordinary member operation emitted a moderation event")
			}
			return
		}
		a := "feedgroup.delete"
		if action == httpapi.GroupApprove {
			a = "feedgroup.approve"
		}
		if len(events) != 1 || events[0].Outcome != auditOutcome || events[0].Action.String() != a {
			t.Fatal("group mutation was duplicated or misclassified", events)
		}
	}
	const historical = "管理员通过动态分组信息更新审核成功"
	check(ctx, httpapi.GroupApprove, historical, transport.Succeeded, audit.Succeeded)
	if n, err := group.CountDocuments(ctx, bson.M{"feedGroupUuid": "reviewed", "isUpdatedAfterReview": false}); err != nil || n != 1 {
		t.Fatalf("approval persisted %d rows (%v)", n, err)
	}
	check(ctx, httpapi.GroupEdit, "创建或更新动态分组信息失败，更新失败", transport.BusinessFailure, "")
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	check(stopped, httpapi.GroupAdminDelete, "管理员删除动态分组失败，更新失败", transport.Canceled, audit.Failed)
	if n, err := group.CountDocuments(ctx, key); err != nil || n != 1 {
		t.Fatal("canceled deletion changed the group")
	}
	check(ctx, httpapi.GroupAdminDelete, historical, transport.Succeeded, audit.Succeeded)
	if n, err := group.CountDocuments(ctx, key); err != nil || n != 0 {
		t.Fatal("acknowledged deletion did not remove the group")
	}
	check(ctx, httpapi.GroupAdminDelete, historical, transport.Succeeded, audit.Unchanged)
	check(ctx, httpapi.GroupApprove, historical, transport.Succeeded, audit.Unchanged)
}

type joinedSession struct{}

func (joinedSession) RequireJoined(ctx context.Context) error {
	if mongo.SessionFromContext(ctx) == nil {
		return errors.New("missing real Mongo session")
	}
	return nil
}

type groupReferences struct{}

func (groupReferences) Attach(context.Context, string, string, string, string, string) error {
	return nil
}
func (groupReferences) Detach(ctx context.Context, _, _, _, _ string) error {
	return (joinedSession{}).RequireJoined(ctx)
}
