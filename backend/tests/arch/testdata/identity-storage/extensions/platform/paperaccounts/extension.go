package paperaccounts

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts"
	account "github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	invite "github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
	verify "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
)

type state struct {
	UID                                     int64
	Email, Name, UUID, TokenHash, SessionID string
	Claimed                                 bool
}
type store struct {
	account.CredentialStore
	invite.Repository
	mu sync.Mutex
}
type factorStore struct {
	verify.FactorStorage
	mu       sync.Mutex
	consumed map[string]bool
}
type Guard struct{}

func (Guard) Optional(fn func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fn(w, r, nil) }
}
func (Guard) RequireActiveSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return http.NotFound
}

func (Guard) RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return http.NotFound
}
func (Guard) RequirePermission(string, func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return http.NotFound
}

type Outputs struct {
	Accounts account.CredentialStore
	Claims   invite.Claims
	Profiles accounts.Profiles
	Factors  verify.FactorStorage
	Invites  invite.Repository
	Guard    Guard
}

func Bind() (out Outputs, err error) {
	s := new(store)
	return Outputs{Accounts: s, Claims: s, Profiles: s, Factors: &factorStore{consumed: map[string]bool{}}, Invites: s, Guard: Guard{}}, nil
}

type ownerTx struct {
	context.Context
	owner *store
	next  *state
}

func readState() (state, error) {
	raw, err := os.ReadFile("independent-store.json")
	if errors.Is(err, os.ErrNotExist) {
		return state{}, nil
	}
	if err != nil {
		return state{}, err
	}
	var item state
	err = json.Unmarshal(raw, &item)
	return item, err
}

func (s *store) Within(ctx context.Context, work func(context.Context) error) error {
	return s.update(ctx, func(next *state) error {
		return work(&ownerTx{Context: ctx, owner: s, next: next})
	})
}

func (s *store) update(ctx context.Context, change func(*state) error) error {
	if _, ok := ctx.(*ownerTx); ok {
		return errors.New("cross-owner transaction")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := readState()
	if err != nil {
		return err
	}
	if err = change(&next); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err = os.WriteFile("independent-store.pending", raw, 0600); err != nil {
		return err
	}
	return os.Rename("independent-store.pending", "independent-store.json")
}

func (s *store) tx(ctx context.Context) *state {
	tx, ok := ctx.(*ownerTx)
	if !ok || tx.owner != s {
		panic("detached account write")
	}
	return tx.next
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
	p.TokenHash = tokenHash(record.Token)
	return nil
}
func (s *store) CreateSession(ctx context.Context, id string, uid int64, token, _ string, now, expires int64) (string, error) {
	p := s.tx(ctx)
	if id == "" || p.UUID != id || p.UID != uid || token == "" || tokenHash(token) != p.TokenHash || expires <= now {
		return "", errors.New("session/account mismatch")
	}
	p.SessionID = "paper-session"
	return p.SessionID, nil
}

func (s *store) EmailExists(ctx context.Context, email string) (bool, error) {
	item, err := readState()
	return item.Email == email, err
}

const code = "ABCD-EF01-2345"

func (s *store) Available(ctx context.Context, v string) (bool, error) {
	item, err := readState()
	return v == code && !item.Claimed, err
}

func (s *store) Claim(ctx context.Context, v string, uid int64, uuid string, now int64) (bool, error) {
	claimed := false
	err := s.update(ctx, func(p *state) error {
		if v != code || p.Claimed || uuid == "" || p.UUID != uuid || p.UID != uid || p.SessionID == "" || now == 0 {
			return nil
		}
		p.Claimed = true
		claimed = true
		return nil
	})
	return claimed, err
}

func (s *store) ReleaseClaim(ctx context.Context, v, id string) error {
	return s.update(ctx, func(p *state) error {
		if v != code || p.UUID != id || !p.Claimed {
			return errors.New("claim ownership mismatch")
		}
		p.Claimed = false
		return nil
	})
}

func (s *store) RollbackRegistration(ctx context.Context, id string) error {
	return s.update(ctx, func(p *state) error {
		if p.UUID != id || p.Claimed || p.Name != "" {
			return errors.New("account rollback out of order")
		}
		*p = state{UID: p.UID}
		return nil
	})
}

func (s *store) Invitation(ctx context.Context, v string) (invite.Invitation, error) {
	if v != code {
		return invite.Invitation{}, invite.ErrNotFound
	}
	item, err := readState()
	row := invite.Invitation{Code: code}
	if item.Claimed {
		row.Assignee = &item.UID
		row.AssigneeUUID = item.UUID
	}
	return row, err
}

func (s *store) NormalizeUsername(n string) string { return n }
func (s *store) Seed(ctx context.Context, id string, uid int64, name string, _ *string, _ int64) error {
	return s.update(ctx, func(p *state) error {
		if id != p.UUID || uid != p.UID || !p.Claimed {
			return errors.New("incomplete preceding owner writes")
		}
		p.Name = name
		if name == "rollback" {
			return errors.New("profile rejected the write")
		}
		return nil
	})
}
func (s *factorStore) ClaimEmail(ctx context.Context, bound bool, owner, purpose string, _ time.Time, max int, _ time.Duration) (verify.EmailChallenge, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if bound || purpose != "registration" || max == 0 || s.consumed[owner] {
		return verify.EmailChallenge{}, errors.New("old generation")
	}
	return verify.EmailChallenge{ID: "receipt/" + owner, Code: "123456"}, ctx.Err()
}
func (s *factorStore) ConsumeEmail(ctx context.Context, _ bool, row verify.EmailChallenge) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(row.ID) < 9 {
		return errors.New("changed independent receipt identity")
	}
	s.consumed[row.ID[len("receipt/"):]] = true
	return ctx.Err()
}
func (s *factorStore) AccountByEmail(ctx context.Context, email string) (verify.FactorAccount, error) {
	return verify.FactorAccount{UUID: "local", Email: email, Type: "email"}, ctx.Err()
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
