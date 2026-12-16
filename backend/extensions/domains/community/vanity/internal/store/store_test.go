package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/vanity/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestVanityReservationTTLExpirationReclaimsStuckVouchersAndVaultEntries(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.vanity", store.Schema())
	st := &store.VanityStore{Store: ds}
	ctx := t.Context()
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC).UnixMilli()

	// 1. Create an available vault UID 777 and an open voucher.
	if _, err := st.CreateVaultEntry(ctx, api.CreateVaultEntryInput{
		Kind:   api.KindUID,
		Number: 777,
		Status: api.VaultStatusAvailable,
		Tier:   api.TierLegendary,
		Now:    now,
	}); err != nil {
		t.Fatalf("CreateVaultEntry(777): %v", err)
	}
	vch, err := st.IssueVoucher(ctx, api.IssueVoucherInput{
		VoucherCode:    "OPEN-777",
		AllowedTiers:   []string{api.TierLegendary},
		OwnerAccountID: "acc-1",
		Now:            now,
	})
	if err != nil {
		t.Fatalf("IssueVoucher: %v", err)
	}

	// Reserve for redeem and simulate process crash before SwapUID / FinalizeVoucherRedeem!
	uid777 := int64(777)
	res1, err := st.ReserveVoucherForRedeem(ctx, vch.VoucherCode, "acc-1", &uid777, now)
	if err != nil {
		t.Fatalf("initial ReserveVoucherForRedeem: %v", err)
	}

	// While lease is still active (< DefaultReservationTTLMillis), concurrent retry must be blocked.
	if _, err := st.ReserveVoucherForRedeem(ctx, vch.VoucherCode, "acc-1", &uid777, now+1000); !errors.Is(err, api.ErrVoucherAlreadyRedeemed) {
		t.Fatalf("expected active reservation lease to block concurrent redeem, got %v", err)
	}

	// Once reservedUntil expires, retrying ReserveVoucherForRedeem must reclaim both voucher and vault entry!
	expiredNow := now + api.DefaultReservationTTLMillis + 1000
	res2, err := st.ReserveVoucherForRedeem(ctx, vch.VoucherCode, "acc-1", &uid777, expiredNow)
	if err != nil {
		t.Fatalf("expected expired stuck reservation to be reclaimed on retry, got %v (prev=%+v)", err, res1)
	}
	finalVch, err := st.FinalizeVoucherRedeem(ctx, res2, "acc-1", 10001, 777, expiredNow+500)
	if err != nil || finalVch.Status != api.VoucherStatusRedeemed || finalVch.ReservedUntil != nil {
		t.Fatalf("FinalizeVoucherRedeem failed: %+v err=%v", finalVch, err)
	}

	// Finalized voucher must NEVER be reclaimed even far in the future.
	if _, err := st.ReserveVoucherForRedeem(ctx, vch.VoucherCode, "acc-1", &uid777, expiredNow+10*api.DefaultReservationTTLMillis); !errors.Is(err, api.ErrVoucherAlreadyRedeemed) {
		t.Fatalf("finalized voucher must remain redeemed forever, got %v", err)
	}

	// 2. Vault entry with explicit status="reserved" and expired reservedUntil transitions back to "available"
	// and can be claimed by an open voucher, and voucher stuck in status="reserved" with expired reservedUntil is also reclaimed!
	holdExpiry := now + 60_000
	if _, err := st.CreateVaultEntry(ctx, api.CreateVaultEntryInput{
		Kind:          api.KindUID,
		Number:        999,
		Status:        api.VaultStatusReserved,
		Tier:          api.TierEpic,
		ReservedUntil: &holdExpiry,
		Now:           now,
	}); err != nil {
		t.Fatalf("CreateVaultEntry(999): %v", err)
	}
	vch2, err := st.IssueVoucher(ctx, api.IssueVoucherInput{
		VoucherCode:    "OPEN-999",
		AllowedTiers:   []string{api.TierEpic},
		OwnerAccountID: "acc-2",
		Now:            now,
	})
	if err != nil {
		t.Fatalf("IssueVoucher(2): %v", err)
	}
	// Force voucher into stuck "reserved" state with expired reservedUntil.
	if _, err := ds.Collection("vanity-vouchers").UpdateOne(
		ctx,
		datastore.Eq("voucherId", vch2.VoucherID),
		datastore.NewMutation().Set("status", api.VoucherStatusReserved).Set("reservedUntil", holdExpiry),
		false,
	); err != nil {
		t.Fatal(err)
	}

	uid999 := int64(999)
	// Before holdExpiry -> blocked.
	if _, err := st.ReserveVoucherForRedeem(ctx, vch2.VoucherCode, "acc-2", &uid999, now+10_000); !errors.Is(err, api.ErrVoucherAlreadyRedeemed) {
		t.Fatalf("expected active reserved voucher hold to block before expiry, got %v", err)
	}
	// After holdExpiry -> both reserved voucher and reserved vault entry reclaim and succeed!
	res3, err := st.ReserveVoucherForRedeem(ctx, vch2.VoucherCode, "acc-2", &uid999, holdExpiry+1)
	if err != nil || !res3.HadVaultEntry || res3.TargetUID != 999 {
		t.Fatalf("expected expired reserved voucher + vault entry to be reclaimed, got res=%+v err=%v", res3, err)
	}
}
