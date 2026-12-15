package domain_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/domain"
)

func TestDomainValueAliasesPreserveStructuralIdentity(t *testing.T) {
	rawAcct := struct {
		AccountID string
		UID       int64
		Email     string
		Roles     []string
		CreatedAt int64
	}{AccountID: "acct-1", UID: 42}
	var sharedAcct domain.AccountSummary = rawAcct
	if sharedAcct.UID != 42 {
		t.Fatalf("unexpected UID: %d", sharedAcct.UID)
	}

	rawCard := struct {
		AccountID string
		UID       int64
		Username  string
		Nickname  string
		Avatar    string
		Signature string
		Gender    string
	}{AccountID: "acct-1", UID: 42, Username: "alice"}
	var sharedCard domain.ProfileCard = rawCard
	if sharedCard.Username != "alice" {
		t.Fatalf("unexpected Username: %s", sharedCard.Username)
	}
}
