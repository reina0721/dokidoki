package registration

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
)

type registrationAuditFixture struct {
	api.CredentialStore
	inside             bool
	attempts           int
	result             error
	events             []audit.Event
	eventInTransaction bool
	attempted          string
}

func (f *registrationAuditFixture) Record(_ context.Context, e audit.Event) error {
	f.events = append(f.events, e)
	f.eventInTransaction = f.eventInTransaction || f.inside
	return audit.ErrUnconfirmed
}
func (f *registrationAuditFixture) Within(ctx context.Context, op func(context.Context) error) error {
	f.inside = true
	defer func() { f.inside = false }()
	for range 2 {
		f.attempts++
		if err := op(ctx); err != nil {
			return err
		}
	}
	return f.result
}
func (*registrationAuditFixture) NextUID(context.Context) (int64, error) { return 42, nil }
func (*registrationAuditFixture) EmailExists(context.Context, string) (bool, error) {
	return false, nil
}
func (f *registrationAuditFixture) InsertAccount(_ context.Context, a api.Credentials) error {
	f.attempted = a.UUID
	return nil
}
func (*registrationAuditFixture) Available(context.Context, string) (bool, error) { return true, nil }
func (*registrationAuditFixture) Claim(context.Context, string, int64, string, int64) (bool, error) {
	return true, nil
}
func (*registrationAuditFixture) NormalizeUsername(string) string { return "sample" }
func (*registrationAuditFixture) Seed(context.Context, string, int64, string, *string, int64) error {
	return nil
}
func (*registrationAuditFixture) VerifyEmail(context.Context, string, string, string) error {
	return nil
}

func TestRegistrationAuditsOnceAfterTransactionResult(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want audit.Outcome
	}{
		{"committed", nil, audit.Succeeded},
		{"uncertain", transaction.ErrCommitUnknown, audit.Unconfirmed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &registrationAuditFixture{result: tc.err}
			s := Accounts{Store: f, UIDs: f, Invitations: f, Profiles: f, Proofs: f, Tx: f, Audit: f}
			in := api.RegistrationInput{Email: "private@example.test", PasswordHash: "private", VerificationCode: "000001"}
			r := s.Register(t.Context(), in)
			if (r.State == api.AccountRegistered) != (tc.err == nil) || f.attempts != 2 || len(f.events) != 1 || f.eventInTransaction {
				t.Fatal("audit changed the transaction outcome or repeated on retry")
			}
			e := f.events[0]
			if e.Action.String() != "accounts.register" || e.Outcome != tc.want || e.Actor != (audit.Reference{}) || f.attempted == "" || e.Object != audit.Ref("account", f.attempted) {
				t.Fatal("incorrect registration fact", e)
			}
		})
	}
}

func TestBusyRegistrationLeavesOneUseProofUntouched(t *testing.T) {
	p, err := credentials.NewPasswords(credentials.PasswordSettings{MaxInFlight: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, release, err := p.ReserveHash(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	f := new(registrationAuditFixture)
	s := Accounts{Store: f, Invitations: f, Profiles: f, Passwords: p} // A proof or transaction call would panic.
	r := s.Register(t.Context(), api.RegistrationInput{Email: "known@example.test", Username: "name", PasswordHash: "proof", VerificationCode: "000001"})
	if r.State != api.HashReservationFailed || r.Cause == nil || f.attempts != 0 {
		t.Fatal("busy registration crossed proof boundary")
	}
}

type registrationWall struct{ at time.Time }

func (w registrationWall) Now() time.Time { return w.at }

type records struct {
	*registrationAuditFixture
	rows []api.Credentials
}

func (f *records) InsertAccount(_ context.Context, r api.Credentials) error {
	f.rows = append(f.rows, r)
	return nil
}
func TestRegistrationSourcesRemainStableAcrossTransactionAttempts(t *testing.T) {
	for _, failure := range []bool{false, true} {
		f := &records{registrationAuditFixture: new(registrationAuditFixture)}
		var draws []int
		random := entropy.GenerateFunc(func(alphabet string, n int) (string, error) {
			draws = append(draws, n)
			if f.inside || alphabet != "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789" {
				t.Fatal("randomness moved inside transaction or alphabet changed")
			}
			if failure && len(draws) == 3 {
				return "", errors.New("injected failure")
			}
			return strings.Repeat(alphabet[len(draws)-1:len(draws)], n), nil
		})
		wall := registrationWall{time.UnixMilli(789)}
		s := Accounts{Store: f, UIDs: f, Invitations: f, Proofs: f, Profiles: f, Tx: f, Random: random, Clock: wall}
		r := s.Register(t.Context(), api.RegistrationInput{Email: "user@example.test", PasswordHash: "proof", VerificationCode: "000001"})
		if len(draws) != 3 || draws[0] != 24 || draws[1] != 64 || draws[2] != 64 || (r.State == api.AccountRegistered) == failure {
			t.Fatal("incorrect account credential generation")
		}
		if failure {
			if f.attempts != 0 || len(f.rows) != 0 || r.State != api.SessionCredentialsFailed || r.Cause == nil {
				t.Fatal("failed draw reached persistence")
			}
			continue
		}
		if len(f.rows) != 2 {
			t.Fatal("did not exercise transaction retry")
		}
		for _, row := range f.rows {
			if row.Created != 789 || row.Edited != 789 || row.PasswordUpdated != 789 || row.UUID != strings.Repeat("A", 24) || row.Token != strings.Repeat("B", 64) || row.Hint != strings.Repeat("C", 64) {
				t.Fatal("transaction retried with different credentials or wall time")
			}
		}
	}
}

type failingProof struct {
	cause  error
	cancel context.CancelFunc
}

func (f failingProof) VerifyEmail(ctx context.Context, _, _, _ string) error {
	if f.cancel != nil {
		f.cancel()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return f.cause
}

type refusedProof struct{}

func (refusedProof) Error() string          { panic("provider detail must remain private") }
func (refusedProof) BusinessRejected() bool { return true }

func TestRegistrationKeepsProofCauseAndAuditDecision(t *testing.T) {
	databaseErr := errors.New("unavailable")
	for _, tc := range []struct {
		name   string
		cause  error
		cancel bool
		want   audit.Outcome
	}{
		{"refused", refusedProof{}, false, audit.Denied},
		{"dependency", databaseErr, false, audit.Failed},
		{"canceled", context.Canceled, true, audit.Failed},
		{"deadline", context.DeadlineExceeded, false, audit.Failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var cancelProof context.CancelFunc
			if tc.cancel {
				cancelProof = cancel
			}
			fixture := new(registrationAuditFixture)
			s := Accounts{Store: fixture, Invitations: fixture, Profiles: fixture, Audit: fixture, Proofs: failingProof{cause: tc.cause, cancel: cancelProof}}
			r := s.Register(ctx, api.RegistrationInput{Email: "user@example.test", VerificationCode: "000001", PasswordHash: "proof"})
			if r.State != api.RegistrationProofFailed || !errors.Is(r.Cause, tc.cause) || r.UID != nil || r.Token != "" || fixture.attempts != 0 || len(fixture.events) != 1 || fixture.events[0].Outcome != tc.want {
				t.Fatal("registration published credentials or lost verification / audit classification")
			}
		})
	}
}
