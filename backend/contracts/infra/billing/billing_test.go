package billing_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
)

func TestComputeSplitConservesExactCents(t *testing.T) {
	rules := []billing.SplitRule{
		{RecipientAccountID: "acct-a", Role: "primary", ShareBps: 3334},
		{RecipientAccountID: "acct-b", Role: "editor", ShareBps: 3333},
		{RecipientAccountID: "acct-c", Role: "music", ShareBps: 3333},
	}
	for _, total := range []int64{0, 1, 2, 3, 100, 999, 10001} {
		allocs, err := billing.ComputeSplit(total, rules)
		if err != nil {
			t.Fatalf("total=%d: unexpected error: %v", total, err)
		}
		var sum int64
		for _, a := range allocs {
			if a.AmountCents < 0 {
				t.Fatalf("total=%d: negative allocation %+v", total, a)
			}
			sum += a.AmountCents
		}
		if sum != total {
			t.Fatalf("total=%d: sum=%d != total (%+v)", total, sum, allocs)
		}
	}
}

func TestComputeSplitRejectsInvalidRules(t *testing.T) {
	if _, err := billing.ComputeSplit(-1, []billing.SplitRule{{RecipientAccountID: "a", ShareBps: 10000}}); err == nil {
		t.Fatal("expected error for negative total")
	}
	if _, err := billing.ComputeSplit(100, []billing.SplitRule{{RecipientAccountID: "a", ShareBps: 5000}}); err == nil {
		t.Fatal("expected error when bps sum != 10000")
	}
	if _, err := billing.ComputeSplit(100, []billing.SplitRule{
		{RecipientAccountID: "a", ShareBps: 5000},
		{RecipientAccountID: "a", ShareBps: 5000},
	}); err == nil {
		t.Fatal("expected error for duplicate recipients")
	}
}

func TestComputeFeeAndNormalizeCurrency(t *testing.T) {
	fee, net, err := billing.ComputeFee(999, 1500)
	if err != nil {
		t.Fatal(err)
	}
	if fee != 149 || net != 850 || fee+net != 999 {
		t.Fatalf("got fee=%d net=%d", fee, net)
	}
	if c, err := billing.NormalizeCurrency(" cny "); err != nil || c != "CNY" {
		t.Fatalf("NormalizeCurrency = (%q, %v)", c, err)
	}
	if _, err := billing.NormalizeCurrency("US"); err == nil {
		t.Fatal("expected invalid currency error")
	}
}
