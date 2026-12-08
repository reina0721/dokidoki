package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
	"testing"
)

func TestCircleAdminAuthorization(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.circles", Schema())
	st := &CircleStore{Store: ds}
	circle, _, err := st.CreateCircle(ctx, api.CreateCircleInput{Slug: "alias", Name: "Circle", OwnerAccountID: "owner", OwnerUID: 1, Status: api.CircleStatusActive, Now: 1})
	if err != nil {
		t.Fatal(err)
	}
	check := func(id, user string, active, admin bool) {
		t.Helper()
		available, allowed, err := st.CheckCircleAdmin(ctx, id, user)
		if err != nil || available != active || allowed != admin {
			t.Errorf("id=%s user=%s active=%v admin=%v err=%v", id, user, available, allowed, err)
		}
	}
	id := circle.CircleID
	check(circle.Slug, "owner", false, false)
	check("missing", "owner", false, false)
	check(id, "owner", true, true)
	check(id, "outsider", true, false)
	if _, err := st.JoinDirect(ctx, id, "other", 2, nil, 2); err != nil {
		t.Fatal(err)
	}
	check(id, "other", true, false)
	for _, role := range []string{api.RoleModerator, api.RoleAdmin, api.RoleMember} {
		if _, err := st.UpdateMemberRole(ctx, id, 2, role, "owner", 1, "", 3); err != nil {
			t.Fatal(err)
		}
		check(id, "other", true, role == api.RoleAdmin)
	}
	if _, err := ds.Collection(circlesCollection).UpdateOne(ctx, datastore.Eq("circleId", id), datastore.NewMutation().Set("status", api.CircleStatusArchived), false); err != nil {
		t.Fatal(err)
	}
	check(id, "owner", false, false)
}
