package paperaccounts

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts"
	account "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations"
	invite "github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
	verify "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
)

type state struct {
	UID                      int64
	Email, Name, UUID, Token string
	Claimed                  bool
}
type store struct {
	account.CredentialStore
	invite.Repository
	active *state
	data   state
}
type factorStore struct {
	verify.FactorStorage
	consumed map[string]bool
}
type grants struct {
	invitations.Guard
	account.Subjects
}

func (grants) Protect(_ bool, _ func(http.ResponseWriter), _ func(http.ResponseWriter, *http.Request, invitations.Subject) (func(), bool)) http.HandlerFunc {
	return http.NotFound
}

type Outputs struct {
	Accounts account.CredentialStore
	UIDs     account.UIDSequence
	Rotation account.SessionRotation
	Tx       transaction.Transactor
	Claims   invite.Claims
	Profiles accounts.Profiles
	Factors  verify.FactorStorage
	Invites  invite.Repository
	Sessions account.Subjects
	Guard    invitations.Guard
}

func Bind() (out Outputs, err error) {
	s := new(store)
	payload, err := os.ReadFile("independent-store.json")
	if err == nil {
		if err = json.Unmarshal(payload, &s.data); err != nil {
			return out, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return out, err
	}
	g := grants{}
	return Outputs{
		Accounts: s, UIDs: s, Rotation: s, Tx: s, Claims: s, Profiles: s,
		Factors: &factorStore{consumed: map[string]bool{}}, Invites: s, Sessions: g, Guard: g,
	}, nil
}

type txKey struct{}

func (s *store) Within(ctx context.Context, work func(context.Context) error) error {
	next := s.data
	s.active = &next
	defer func() { s.active = nil }()
	if err := work(context.WithValue(ctx, txKey{}, s.active)); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err = os.WriteFile("independent-store.pending", raw, 0600); err != nil {
		return err
	}
	if err = os.Rename("independent-store.pending", "independent-store.json"); err != nil {
		return err
	}
	s.data = next
	return nil
}
func (s *store) tx(ctx context.Context) *state {
	if s.active == nil || ctx.Value(txKey{}) != s.active {
		panic("detached owner write")
	}
	return s.active
}
func (s *store) NextUID(ctx context.Context) (int64, error) {
	p := s.tx(ctx)
	p.UID++
	return p.UID, nil
}
func (s *store) InsertAccount(ctx context.Context, record account.Credentials) error {
	p := s.tx(ctx)
	if record.UID == nil || *record.UID != p.UID {
		return errors.New("account sequence changed")
	}
	p.Email = record.Email
	p.UUID = record.UUID
	p.Token = record.Token
	return nil
}
func (s *store) EmailExists(ctx context.Context, email string) (bool, error) {
	return s.data.Email == email, ctx.Err()
}

const code = "KIRA-ABCD-EF01"

func (s *store) Available(ctx context.Context, v string) (bool, error) {
	return v == code && !s.data.Claimed, ctx.Err()
}
func (s *store) Claim(ctx context.Context, v string, uid int64, uuid string, now int64) (bool, error) {
	p := s.tx(ctx)
	if v != code || p.Claimed || uuid == "" || p.UID != uid || now == 0 {
		return false, nil
	}
	p.Claimed = true
	return true, nil
}
func (s *store) Invitation(ctx context.Context, v string) (invite.Invitation, error) {
	if v != code {
		return invite.Invitation{}, invite.ErrNotFound
	}
	row := invite.Invitation{Code: code}
	if s.data.Claimed {
		row.Assignee = &s.data.UID
	}
	return row, ctx.Err()
}
func (s *store) NormalizeUsername(n string) string { return n }
func (s *store) Seed(ctx context.Context, _ string, _ int64, name string, _ *string, _ int64) error {
	p := s.tx(ctx)
	p.Name = name
	if name == "rollback" {
		return errors.New("profile rejected the write")
	}
	return nil
}
func (s *factorStore) ClaimEmail(ctx context.Context, bound bool, owner, purpose string, _ time.Time, max int, _ time.Duration) (verify.EmailChallenge, error) {
	if bound || purpose != "registration" || max == 0 || s.consumed[owner] {
		return verify.EmailChallenge{}, errors.New("old generation")
	}
	return verify.EmailChallenge{ID: "receipt/" + owner, Code: "123456"}, ctx.Err()
}
func (s *factorStore) ConsumeEmail(ctx context.Context, _ bool, row verify.EmailChallenge) error {
	if len(row.ID) < 9 {
		return errors.New("changed independent receipt identity")
	}
	s.consumed[row.ID[len("receipt/"):]] = true
	return ctx.Err()
}
func (s *factorStore) AccountByEmail(ctx context.Context, email string) (verify.FactorAccount, error) {
	return verify.FactorAccount{UUID: "local", Email: email, Type: "email"}, ctx.Err()
}

func (s *store) LogoutMatched(ctx context.Context, uuid, token, next, hint string, at int64) (matched bool, err error) {
	err = s.Within(ctx, func(tx context.Context) error {
		row := s.tx(tx)
		if row.UUID == uuid && row.Token == token {
			row.Token = next
			matched = true
		}
		return nil
	})
	return matched, err
}
