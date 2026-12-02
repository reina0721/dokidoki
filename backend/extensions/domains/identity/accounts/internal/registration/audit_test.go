package registration

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"go.mongodb.org/mongo-driver/v2/mongo"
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
		{"uncertain", mongo.CommandError{Labels: []string{"UnknownTransactionCommitResult"}}, audit.Unconfirmed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &registrationAuditFixture{result: tc.err}
			s := Accounts{Store: f, Invitations: f, Profiles: f, Proofs: f, Tx: f, Audit: f}
			in := api.RegistrationInput{Email: "private@example.test", PasswordHash: "private", VerificationCode: "000001"}
			r := s.Register(t.Context(), in)
			if r.Success != (tc.err == nil) || f.attempts != 2 || len(f.events) != 1 || f.eventInTransaction {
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
	if r.Success || r.Message != "用户注册失败：无法保存用户资料" || f.attempts != 0 {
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
		s := Accounts{Store: f, Invitations: f, Proofs: f, Profiles: f, Tx: f, Random: random, Clock: wall}
		r := s.Register(t.Context(), api.RegistrationInput{Email: "user@example.test", PasswordHash: "proof", VerificationCode: "000001"})
		if len(draws) != 3 || draws[0] != 24 || draws[1] != 64 || draws[2] != 64 || r.Success == failure {
			t.Fatal("incorrect account credential generation")
		}
		if failure {
			if f.attempts != 0 || len(f.rows) != 0 || r.Message != "用户注册失败：无法保存用户资料" {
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
