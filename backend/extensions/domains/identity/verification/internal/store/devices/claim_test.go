package devices

import (
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestClaimRequiresUniquePendingDeviceAndOnlyChargesChosenTicket(t *testing.T) {
	ctx := t.Context()
	// Intentionally omit unique indexes to simulate legacy duplicate pending rows.
	legacySchema := datastore.SchemaSpec{
		ID: "verification.devices.legacy",
		Collections: []datastore.CollectionSpec{
			{Name: "user-totp-authenticators"},
		},
	}
	ds := datastoretest.NewStore(t, "domains.verification", legacySchema)
	s := Devices{Store: ds}
	now := time.UnixMilli(1000000000000)
	for _, id := range []string{"uri-one", "uri-one", "uri-two"} {
		if err := s.SavePendingTOTP(ctx, "owner", "fixture-secret", id, now.UnixMilli()); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.ClaimTOTP(ctx, "owner", "uri-one", now, 5, time.Hour); !errors.Is(err, datastore.ErrNotFound) {
		t.Fatal("ambiguous proof matched", err)
	}
	if _, err := s.ClaimTOTP(ctx, "owner", "uri-two", now, 5, time.Hour); err != nil {
		t.Fatal(err)
	}
	untouched, err := s.collection().Count(ctx, datastore.And(datastore.Eq("otpAuth", "uri-one"), datastore.Eq("attempts", 0)))
	if err != nil || untouched != 2 {
		t.Fatal("ambiguous records were charged", untouched, err)
	}
	charged, err := s.collection().Count(ctx, datastore.And(datastore.Eq("otpAuth", "uri-two"), datastore.Eq("attempts", 1)))
	if err != nil || charged != 1 {
		t.Fatal("unique device charge missing", charged, err)
	}
}
