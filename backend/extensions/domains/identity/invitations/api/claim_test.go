package api_test

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/issue"
	"testing"
)

func TestClaimsRejectInvalidCodeBeforeMongoStartup(t *testing.T) {
	var claim api.Claims = issue.Claims{}
	if ok, err := claim.Available(t.Context(), "not-an-invite"); err != nil || ok {
		t.Fatal(ok, err)
	}
}
