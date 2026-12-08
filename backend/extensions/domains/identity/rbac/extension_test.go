package rbac

import (
	"context"
	"errors"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type sink struct{ got datastore.SchemaSpec }

func (s *sink) AddSchema(v datastore.SchemaSpec) error { s.got = v; return nil }

type accountSummary = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
	CreatedAt int64
}

type stubDirectory struct{}

func (stubDirectory) ByAccountID(_ context.Context, id string) (accountSummary, bool, error) {
	return accountSummary{AccountID: id, Roles: []string{"admin"}}, true, nil
}
func (stubDirectory) ByUID(context.Context, int64) (accountSummary, bool, error) {
	return accountSummary{}, false, nil
}
func (stubDirectory) BatchByAccountIDs(context.Context, []string) (map[string]accountSummary, error) {
	return map[string]accountSummary{}, nil
}
func (stubDirectory) BatchByUIDs(context.Context, []int64) (map[int64]accountSummary, error) {
	return map[int64]accountSummary{}, nil
}

type unavailableCollection struct{ datastore.Collection }

func (unavailableCollection) Count(context.Context, datastore.Filter) (int64, error) {
	return 0, datastore.ErrUnavailable
}

type unavailableStore struct{ datastore.Store }

func (unavailableStore) Collection(string) datastore.Collection { return unavailableCollection{} }

func TestSetupContributesSchemaAndPermissionUsesDirectory(t *testing.T) {
	var s sink
	if err := RegisterSetup(SetupInputs{Schemas: &s}); err != nil || s.got.ID != "rbac" || s.got.Order != 10 || s.got.Suborder != 0 || len(s.got.Collections) != 2 {
		t.Fatal("wrong passive setup", err)
	}

	// Verify store error propagation through decision path.
	failingPaths, err := OpenPath(PermissionInputs{
		Store:    unavailableStore{},
		Accounts: stubDirectory{},
	})
	if err != nil {
		t.Fatal(err)
	}
	selected := &observedPaths{EffectivePaths: failingPaths}
	p, err := RegisterDecision(DecisionInputs{Paths: selected})
	if err != nil {
		t.Fatal(err)
	}
	ok, err := p.AllowedPermission(t.Context(), access.Principal{AccountID: "actor"}, "admin.rbac.roles.read")
	if ok || !selected.called || !errors.Is(err, datastore.ErrUnavailable) {
		t.Fatal("wrong permission result", ok, selected.called, err)
	}

	// Verify real datastore lookup via directory -> rbac-roles.
	ds := datastoretest.NewStore(t, "domains.rbac", s.got)
	if err := ds.Collection("rbac-roles").InsertOne(t.Context(), datastore.Document{
		"roleUuid":           "r1",
		"roleName":           "admin",
		"apiPathPermissions": []string{"admin.rbac.roles.read"},
	}); err != nil {
		t.Fatal(err)
	}
	realPaths, err := OpenPath(PermissionInputs{Store: ds, Accounts: stubDirectory{}})
	if err != nil {
		t.Fatal(err)
	}
	realDec, err := RegisterDecision(DecisionInputs{Paths: realPaths})
	if err != nil {
		t.Fatal(err)
	}
	allowed, err := realDec.AllowedPermission(t.Context(), access.Principal{AccountID: "actor"}, "admin.rbac.roles.read")
	if err != nil || !allowed {
		t.Fatalf("expected allowed=true, got %v err=%v", allowed, err)
	}
}

type observedPaths struct {
	EffectivePaths
	called bool
}

func (s *observedPaths) LookupPermission(ctx context.Context, principal access.Principal, perm string) (bool, error) {
	s.called = principal.AccountID == "actor"
	return s.EffectivePaths.LookupPermission(ctx, principal, perm)
}

var _ func(RouteInputs) error = RegisterRoutes
