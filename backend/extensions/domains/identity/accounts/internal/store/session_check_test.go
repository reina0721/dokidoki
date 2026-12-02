package store

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/event"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/x/mongo/driver/drivertest"
)

func TestIdentityQueries(t *testing.T) {
	var commands []bson.Raw
	deployment := drivertest.NewMockDeployment()
	opts := options.Client().SetMonitor(&event.CommandMonitor{
		Started: func(_ context.Context, e *event.CommandStartedEvent) {
			if e.CommandName == "aggregate" {
				commands = append(commands, append(bson.Raw(nil), e.Command...))
			}
		},
	})
	opts.Deployment = deployment
	client, err := mongo.Connect(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Disconnect(context.Background())
	store := New(fixtureDatabase{client.Database("dokidoki")}, nil)
	addBatch := func(batch bson.A) {
		deployment.AddResponses(bson.D{
			{Key: "ok", Value: 1},
			{Key: "cursor", Value: bson.M{"id": int64(0), "ns": "dokidoki.user-auths", "firstBatch": batch}},
		})
	}

	subject := api.Subject{UUID: "actor"}
	for _, count := range []int{0, 1, 2} {
		addBatch(bson.A{bson.M{"n": count}})
		ok, err := store.ValidSession(t.Context(), subject, "candidate")
		if err != nil || ok != (count == 1) {
			t.Fatalf("session with %d matches = %v, error %v", count, ok, err)
		}
	}
	query := commands[0]
	if got := query.Lookup("pipeline", "1", "$limit"); !(got.Type == bson.TypeInt64 && got.Int64() == 2 || got.Type == bson.TypeInt32 && got.Int32() == 2) {
		t.Fatalf("unbounded credential count: %v", got)
	}
	if query.Lookup("collation", "locale").StringValue() != "simple" {
		t.Fatal("case-sensitive credentials require simple collation")
	}
	filter := query.Lookup("pipeline", "0", "$match").Document()
	if filter.Lookup("UUID").StringValue() != "actor" || filter.Lookup("token").StringValue() != "candidate" {
		t.Fatal("session credentials were not checked against the same account")
	}

	uid := int64(0)
	subject = api.Subject{UID: &uid}
	start := len(commands)
	addBatch(bson.A{bson.M{"n": 1}})
	if valid, err := store.ValidSession(t.Context(), subject, "candidate"); err != nil || !valid {
		t.Fatalf("UID session = %v, error %v", valid, err)
	}
	if len(commands) != start+1 {
		t.Fatalf("numeric subject produced %d lookups", len(commands)-start)
	}
	for _, cmd := range commands[start:] {
		match := cmd.Lookup("pipeline", "0", "$match").Document()
		gotID, isNumber := match.Lookup("uid").Int64OK()
		if !isNumber || gotID != 0 || match.Lookup("UUID").Type != 0 {
			t.Fatal("expected numeric uid:0 without UUID")
		}
		if match.Lookup("token").StringValue() != "candidate" {
			t.Fatal("UID and token must match the same account")
		}
	}

	tooLarge := identifier.MaxUID + 1
	for _, subject := range []api.Subject{{}, {UID: &uid, UUID: "other"}, {UID: &tooLarge}} {
		if ok, err := store.ValidSession(t.Context(), subject, "candidate"); err != nil || ok {
			t.Fatal("invalid subject reached credentials query")
		}
	}
	if len(commands) != start+1 {
		t.Fatal("invalid subjects triggered database queries")
	}
}

type fixtureDatabase struct{ db *mongo.Database }

func (f fixtureDatabase) Database() *mongo.Database { return f.db }
