package verification

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"testing"
)

func TestReceiptListRestrictsThePoolBeforeInitialization(t *testing.T) {
	for _, mode := range []string{"list", "acknowledge"} {
		calls := 0
		units := new(unitSink)
		err := BindDeliveryOps(DeliveryOpsInputs{Units: units, Settings: DeliveryOpsSettings{Action: mode}, Statements: struct{ api.ReceiptReview }{}, RestrictToReader: func() {
			if units.unit.ID != "" {
				t.Fatal("restriction applied after registration")
			}
			calls++
		}})
		want := 0
		if mode == "list" {
			want = 1
		}
		if err != nil || calls != want || units.unit.Start == nil {
			t.Fatalf("mode %q restrictions %d, err %v", mode, calls, err)
		}
	}
}
