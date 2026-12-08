package entitlement_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
)

func TestGateConstants(t *testing.T) {
	if entitlement.GateSponsorsOnly == "" || entitlement.GateVIPOnly == "" || entitlement.GatePaid == "" {
		t.Fatal("gate constants must be non-empty")
	}
}
