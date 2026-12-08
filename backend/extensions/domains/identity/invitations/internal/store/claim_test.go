package store

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestClaimRefusesDisallowedRowsAndSupportsCompensatingRelease(t *testing.T) {
	ctx := t.Context()
	ds := datastoretest.NewStore(t, "domains.invitations", Schema())
	s := Store{Store: ds}
	for _, record := range []datastore.Document{
		{"invitationCode": "KIRA-0000-0001", "disabled": true},
		{"invitationCode": "KIRA-0000-0002", "disabled": false, "assignee": int64(5)},
		{"invitationCode": "KIRA-0000-0003", "disabled": false},
	} {
		if err := ds.Collection(invitations).InsertOne(ctx, record); err != nil {
			t.Fatal(err)
		}
	}
	for _, code := range []string{"KIRA-0000-0001", "KIRA-0000-0002", "KIRA-0000-9999"} {
		ok, err := s.Claim(ctx, code, 3, "actor", 1)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			t.Fatal("claimed disabled, already assigned, or missing invitation")
		}
	}
	if ok, err := s.Claim(ctx, "KIRA-0000-0003", 3, "actor", 10); err != nil || !ok {
		t.Fatalf("expected available invitation claim to succeed: ok=%v err=%v", ok, err)
	}
	if ok, err := s.Claim(ctx, "KIRA-0000-0003", 4, "other", 11); err != nil || ok {
		t.Fatalf("expected duplicate claim to fail: ok=%v err=%v", ok, err)
	}
	if err := s.ReleaseClaim(ctx, "KIRA-0000-0003", "actor"); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.Available(ctx, "KIRA-0000-0003"); err != nil || !ok {
		t.Fatalf("expected invitation available after release: ok=%v err=%v", ok, err)
	}
}
