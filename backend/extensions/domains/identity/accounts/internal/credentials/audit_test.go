package credentials

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/security"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type recoveryFixture struct {
	api.CredentialStore
	Proofs
	proofErr, writeErr error
	writes             int
	events             []audit.Event
}

func (f *recoveryFixture) ByEmail(context.Context, string) (api.Credentials, error) {
	return api.Credentials{UUID: "stored-account"}, nil
}
func (f *recoveryFixture) VerifyEmail(context.Context, string, string, string) error {
	return f.proofErr
}
func (f *recoveryFixture) SetPassword(context.Context, api.Credentials, string, string, string, int64) error {
	f.writes++
	return f.writeErr
}
func (f *recoveryFixture) Record(_ context.Context, e audit.Event) error {
	f.events = append(f.events, e)
	return audit.ErrUnconfirmed
}

type invalidRecovery struct{}

func (invalidRecovery) Error() string          { panic("formatted private proof") }
func (invalidRecovery) BusinessRejected() bool { return true }

func TestRecoveryAuditAuthenticatesOnlyAfterProof(t *testing.T) {
	for _, tc := range []struct {
		name         string
		proof, write error
		want         audit.Outcome
		writes       int
	}{
		{"bad proof", invalidRecovery{}, nil, audit.Denied, 0},
		{"commit uncertain", nil, mongo.CommandError{Labels: []string{"UnknownTransactionCommitResult"}}, audit.Unconfirmed, 1},
		{"confirmed", nil, nil, audit.Succeeded, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &recoveryFixture{proofErr: tc.proof, writeErr: tc.write}
			s := Accounts{Store: f, Proofs: f, Audit: f}
			r := s.RecoverPassword(t.Context(), security.PasswordRecovery{Email: "target@example.test", New: "sensitive", Code: "000001"})
			if f.writes != tc.writes || len(f.events) != 1 || r.Committed() != (tc.want == audit.Succeeded) {
				t.Fatal("audit changed recovery outcome")
			}
			e := f.events[0]
			wantActor, wantObject := audit.Reference{}, audit.Reference{}
			if tc.proof == nil {
				wantActor = audit.UUID("stored-account")
				wantObject = audit.Ref("account", "stored-account")
			}
			if e.Action.String() != "accounts.password.recover" || e.Actor != wantActor || e.Object != wantObject || e.Outcome != tc.want {
				t.Fatal("incorrect recovery fact", e)
			}
		})
	}
}

type interruptedRecovery struct{ *recoveryFixture }

func (interruptedRecovery) SetPassword(context.Context, api.Credentials, string, string, string, int64) error {
	panic("write interrupted")
}
func TestInterruptedPasswordWriteHasNoConfirmedOutcome(t *testing.T) {
	f := &recoveryFixture{}
	s := Accounts{Store: interruptedRecovery{f}, Proofs: f, Audit: f}
	defer func() {
		if recover() != "write interrupted" {
			t.Fatal("original failure did not reach caller")
		}
		want := audit.Event{Action: audit.Define("accounts.password.recover"), Actor: audit.UUID("stored-account"), Object: audit.Ref("account", "stored-account"), Outcome: audit.Unconfirmed}
		if len(f.events) != 1 || f.events[0] != want {
			t.Fatal("recovery recorded a definite write outcome", f.events)
		}
	}()
	s.RecoverPassword(t.Context(), security.PasswordRecovery{Email: "account@example.test", New: "new-password", Code: "123456"})
}

func TestRecoverPasswordRejectsFailureBetweenTokenAndHint(t *testing.T) {
	f := new(recoveryFixture)
	calls := 0
	random := entropy.GenerateFunc(func(alphabet string, size int) (string, error) {
		calls++
		if alphabet != accountAlphabet || size != 64 {
			t.Fatal("changed account token alphabet or size")
		}
		if calls == 2 {
			return "", errors.New("private entropy failure")
		}
		return strings.Repeat("A", size), nil
	})
	s := Accounts{Store: f, Proofs: f, Audit: f, Random: random}
	r := s.RecoverPassword(t.Context(), security.PasswordRecovery{Email: "account@example.test", New: "replacement", Code: "123456"})
	if r.Code != security.RecoveryWriteFailed || r.Cause == nil || calls != 2 || f.writes != 0 || len(f.events) != 1 || f.events[0].Outcome != audit.Failed {
		t.Fatal("partially generated credentials reached storage or the response")
	}
}
