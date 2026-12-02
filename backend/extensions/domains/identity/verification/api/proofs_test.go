package api_test

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
)

// Pin the generated provider signature as well as its assignment to an account
// consumer. Adding unrelated methods to the private implementation is harmless.
var _ func(*verification.Runtime) (api.Proofs, error) = verification.RegisterProof

type emailAccounts struct{ verification.AccountState }

func (emailAccounts) FactorByEmail(context.Context, string) (string, string, string, string, string, error) {
	return "user", "user@example.test", "user@example.test", "email", "", nil
}

func TestProofCapabilityUsesPrivateAccountState(t *testing.T) {
	runtime, err := verification.RegisterRuntime(verification.Settings{}, nil, nil, emailAccounts{})
	if err != nil {
		t.Fatal(err)
	}
	provider, err := verification.RegisterProof(runtime)
	if err != nil {
		t.Fatal(err)
	}
	ok, _, active, kind, created := provider.FactorState(t.Context(), "", "", "user@example.test", true)
	if !ok || active == nil || !*active || kind != "email" || created != nil {
		t.Fatal("email state lost a present or optional field")
	}
	var codes api.Codes = provider
	if err := codes.VerifyEmail(t.Context(), "", "", "registration"); err == nil {
		t.Fatal("accepted an empty email proof")
	}
	if err := codes.VerifyLoginTOTP(t.Context(), "user", "", ""); err == nil {
		t.Fatal("accepted a proof without an active session")
	}
}
