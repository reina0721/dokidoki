package store

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/principals"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/event"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/x/mongo/driver/drivertest"
)

type monitoredDB struct{ database *mongo.Database }

func (d monitoredDB) Database() *mongo.Database { return d.database }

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
	account := principals.New(t, mongoadapters.Database{DB: client.Database("dokidoki")})
	store := Roles{Accounts: fixtureSource{}, DB: monitoredDB{client.Database("dokidoki")}}
	addBatch := func(batch bson.A) {
		deployment.AddResponses(bson.D{
			{Key: "ok", Value: 1},
			{Key: "cursor", Value: bson.M{"id": int64(0), "ns": "dokidoki.user-auths", "firstBatch": batch}},
		})
	}

	const path = "/rbac/createRbacRole"
	subject := Subject{UUID: "actor"}
	addBatch(bson.A{bson.M{"_id": 1}})
	if ok, err := store.LookupPath(t.Context(), subject, path); err != nil || !ok {
		t.Fatalf("path permission = %v, error %v", ok, err)
	}
	if len(commands) != 1 {
		t.Fatalf("permission issued %d aggregate commands", len(commands))
	}
	cmd := commands[0]
	for expected, lookup := range map[string][]string{
		"account_rbac_members_v1": {"aggregate"},
		"actor":                   {"pipeline", "0", "$match", "UUID"},
		"rbac-roles":              {"pipeline", "2", "$lookup", "from"},
		"roles":                   {"pipeline", "2", "$lookup", "localField"},
		"roleName":                {"pipeline", "2", "$lookup", "foreignField"},
		path:                      {"pipeline", "3", "$match", "rolesData.apiPathPermissions"},
		"simple":                  {"collation", "locale"},
	} {
		if got, _ := cmd.Lookup(lookup...).StringValueOK(); got != expected {
			t.Errorf("%v = %q, want %q", lookup, got, expected)
		}
	}
	project := cmd.Lookup("pipeline", "1", "$project").Document()
	fields, err := project.Elements()
	if err != nil || len(fields) != 1 || project.Lookup("roles").AsInt64() != 1 {
		t.Fatalf("unexpected fields in account role projection: %v", fields)
	}

	for _, count := range []int{0, 1, 2} {
		addBatch(bson.A{bson.M{"n": count}})
		ok, err := account.ValidSession(t.Context(), subject, "candidate")
		if err != nil || ok != (count == 1) {
			t.Fatalf("session with %d matches = %v, error %v", count, ok, err)
		}
	}
	query := commands[1]
	filter := query.Lookup("pipeline", "0", "$match").Document()
	if filter.Lookup("UUID").StringValue() != "actor" || filter.Lookup("token").StringValue() != "candidate" {
		t.Fatal("session credentials were not checked against the same account")
	}

	uid := int64(0)
	subject = Subject{UID: &uid}
	start := len(commands)
	addBatch(bson.A{bson.M{"_id": 1}})
	if allowed, err := store.LookupPath(t.Context(), subject, path); err != nil || !allowed {
		t.Fatalf("UID permission = %v, error %v", allowed, err)
	}
	addBatch(bson.A{bson.M{"n": 1}})
	if valid, err := account.ValidSession(t.Context(), subject, "candidate"); err != nil || !valid {
		t.Fatalf("UID session = %v, error %v", valid, err)
	}
	if len(commands) != start+2 {
		t.Fatalf("numeric subject produced %d lookups", len(commands)-start)
	}
	for i, cmd := range commands[start:] {
		match := cmd.Lookup("pipeline", "0", "$match").Document()
		gotID, isNumber := match.Lookup("uid").Int64OK()
		if !isNumber || gotID != 0 || match.Lookup("UUID").Type != 0 {
			t.Fatal("expected numeric uid:0 without UUID")
		}
		if i == 1 && match.Lookup("token").StringValue() != "candidate" {
			t.Fatal("UID and token must match the same account")
		}
	}

	tooLarge := int64(1<<53-1) + 1
	for _, subject := range []Subject{{}, {UID: &uid, UUID: "other"}, {UID: &tooLarge}} {
		if ok, err := store.LookupPath(t.Context(), subject, path); err != nil || ok {
			t.Fatal("invalid subject reached permission query")
		}
		if ok, err := account.ValidSession(t.Context(), subject, "candidate"); err != nil || ok {
			t.Fatal("invalid subject reached credentials query")
		}
	}
	if len(commands) != start+2 {
		t.Fatal("invalid subjects triggered database queries")
	}
}
