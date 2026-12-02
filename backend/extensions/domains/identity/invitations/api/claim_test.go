package api_test

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
	"testing"
)

func TestClaimAndProfileProjectionAreUsableBeforeMongoStartup(t *testing.T) {
	c, p, err := invitations.RegisterClaim(nil)
	if err != nil {
		t.Fatal(err)
	}
	var claim api.Claims = c
	if ok, err := claim.Available(t.Context(), "not-an-invite"); err != nil || ok {
		t.Fatal(ok, err)
	}
	if stages := p.InvitationProfileProjection(); len(stages) != 2 || stages[0][0].Key != "$lookup" || stages[1][0].Key != "$unwind" {
		t.Fatal(stages)
	}
}
