package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
)

type document struct {
	UUID                    string   `store:"UUID" json:"-"`
	UID                     *int64   `store:"uid" json:"-"`
	Email                   string   `store:"email" json:"-"`
	EmailLower              string   `store:"emailLowerCase" json:"-"`
	Password                string   `store:"passwordHashHash" json:"-"`
	PasswordHint            *string  `store:"passwordHint,omitempty" json:"-"`
	Token                   string   `store:"token" json:"-"`
	Hint                    string   `store:"userDataBootstrapHint" json:"-"`
	Roles                   []string `store:"roles" json:"-"`
	Factor                  string   `store:"authenticatorType" json:"-"`
	Created                 int64    `store:"userCreateDateTime" json:"-"`
	PasswordUpdated         int64    `store:"passwordUpdateDateTime" json:"-"`
	Edited                  int64    `store:"editDateTime" json:"-"`
	Version                 int      `store:"__v" json:"-"`
	RestrictionState        string   `store:"restrictionState,omitempty" json:"-"`
	MutedUntil              *int64   `store:"mutedUntil,omitempty" json:"-"`
	BannedUntil             *int64   `store:"bannedUntil,omitempty" json:"-"`
	RestrictionReason       string   `store:"restrictionReason,omitempty" json:"-"`
	RestrictedAt            *int64   `store:"restrictedAt,omitempty" json:"-"`
	RestrictedBy            string   `store:"restrictedBy,omitempty" json:"-"`
	LifecycleState          string   `store:"lifecycleState,omitempty" json:"-"`
	DeactivationRequestedAt *int64   `store:"deactivationRequestedAt,omitempty" json:"-"`
	CoolingOffDays          int      `store:"coolingOffDays,omitempty" json:"-"`
	ScheduledDeletionAt     *int64   `store:"scheduledDeletionAt,omitempty" json:"-"`
	MemorializedAt          *int64   `store:"memorializedAt,omitempty" json:"-"`
	MemorialReason          string   `store:"memorialReason,omitempty" json:"-"`
	MemorialCommentPolicy   string   `store:"memorialCommentPolicy,omitempty" json:"-"`
}

type Store struct {
	store        datastore.Store
	jumpPolicy   identifier.IDJumpPolicy
	sessionCache hotcache.Namespace
	clock        clock.Source
}

func New(st datastore.Store) *Store {
	return &Store{store: st, jumpPolicy: identifier.NewJumpTable()}
}

func NewWithCache(st datastore.Store, cache hotcache.Factory, clk clock.Source) (*Store, error) {
	s := New(st)
	s.clock = clk
	if cache != nil {
		ns, err := cache.Namespace(hotcache.Spec{
			Name:       "accounts-session",
			MaxEntries: 8192,
			DefaultTTL: 15 * time.Second,
		})
		if err != nil {
			return nil, err
		}
		s.sessionCache = ns
	}
	return s, nil
}

func (s *Store) WithJumpPolicy(policy identifier.IDJumpPolicy) *Store {
	if policy != nil {
		s.jumpPolicy = policy
	}
	return s
}

func (s *Store) nowMillis() int64 {
	return clock.Now(s.clock).UnixMilli()
}

func (s *Store) accounts() datastore.Collection {
	return s.store.Collection("user-auths")
}

const (
	BootstrapHintPrefix        = "bootstrap:"
	StaleBootstrapWindowMillis = int64(30_000)
)

func isPendingBootstrap(hint string) bool {
	return strings.HasPrefix(hint, BootstrapHintPrefix)
}

func (s *Store) HasAnyAccount(ctx context.Context) (bool, error) {
	var row struct {
		UUID string `store:"UUID"`
		Hint string `store:"userDataBootstrapHint"`
	}
	err := s.accounts().FindOne(
		ctx,
		datastore.Ne("userDataBootstrapHint", ""),
		datastore.FindOneOptions{},
		&row,
	)
	// Fast path: check any finalized account without pending bootstrap prefix.
	err = s.accounts().FindOne(
		ctx,
		datastore.Eq("userDataBootstrapHint", ""),
		datastore.FindOneOptions{Projection: []string{"UUID"}},
		&row,
	)
	if err == nil {
		return true, nil
	}
	if !errors.Is(err, datastore.ErrNotFound) {
		return false, err
	}
	var docs []document
	if fErr := s.accounts().Find(ctx, datastore.All(), datastore.FindOptions{Limit: 16}, &docs); fErr != nil {
		return false, fErr
	}
	for _, d := range docs {
		if !isPendingBootstrap(d.Hint) {
			return true, nil
		}
	}
	return false, nil
}

func (s *Store) EmailExists(ctx context.Context, email string) (bool, error) {
	var row struct {
		UUID string `store:"UUID"`
	}
	err := s.accounts().FindOne(
		ctx,
		datastore.Eq("emailLowerCase", strings.ToLower(email)),
		datastore.FindOneOptions{Projection: []string{"UUID"}},
		&row,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) ByEmail(ctx context.Context, email string) (api.Credentials, error) {
	var account document
	err := s.accounts().FindOne(ctx, datastore.Eq("emailLowerCase", strings.ToLower(email)), datastore.FindOneOptions{}, &account)
	if err == nil && isPendingBootstrap(account.Hint) {
		return api.Credentials{}, absentAccount{datastore.ErrNotFound}
	}
	return api.Credentials(account), normalizeMissing(err)
}

func (s *Store) ByUID(ctx context.Context, uid int64) (api.Credentials, error) {
	if uid <= 0 {
		return api.Credentials{}, absentAccount{datastore.ErrNotFound}
	}
	var account document
	err := s.accounts().FindOne(ctx, datastore.Eq("uid", uid), datastore.FindOneOptions{}, &account)
	if err == nil && isPendingBootstrap(account.Hint) {
		return api.Credentials{}, absentAccount{datastore.ErrNotFound}
	}
	return api.Credentials(account), normalizeMissing(err)
}

func (s *Store) BySession(ctx context.Context, uuid, token string) (api.Credentials, error) {
	if uuid == "" || token == "" {
		return api.Credentials{}, absentAccount{datastore.ErrNotFound}
	}
	var account document
	err := s.accounts().FindOne(ctx, datastore.And(datastore.Eq("UUID", uuid), datastore.Eq("token", token)), datastore.FindOneOptions{}, &account)
	if err == nil && isPendingBootstrap(account.Hint) {
		return api.Credentials{}, absentAccount{datastore.ErrNotFound}
	}
	return api.Credentials(account), normalizeMissing(err)
}

func (s *Store) NextUID(ctx context.Context) (int64, error) {
	if err := s.requireTransaction(ctx); err != nil {
		return 0, err
	}
	next, err := s.store.NextSequence(ctx, "user", 1)
	if err != nil {
		return 0, err
	}
	if s.jumpPolicy != nil {
		if jumped := s.jumpPolicy.NextEligible(next); jumped > next {
			if _, err := s.store.EnsureSequenceAtLeast(ctx, "user", jumped); err != nil {
				return 0, err
			}
			return jumped, nil
		}
	}
	return next, nil
}

// AssignSpecificUID assigns a specific positive public UID to an existing account
// (used for reserved/vanity UID grants, guarded by the unique uid index).
func (s *Store) AssignSpecificUID(ctx context.Context, accountID string, desiredUID int64) error {
	if accountID == "" || desiredUID <= 0 || desiredUID > identifier.MaxUID {
		return errors.New("invalid account ID or desired UID")
	}
	res, err := s.accounts().UpdateOne(
		ctx,
		datastore.Eq("UUID", accountID),
		datastore.NewMutation().Set("uid", desiredUID),
		false,
	)
	if err != nil {
		return err
	}
	if res.Matched != 1 {
		return absentAccount{datastore.ErrNotFound}
	}
	return nil
}

func (s *Store) InsertAccount(ctx context.Context, a api.Credentials) error {
	if err := s.requireTransaction(ctx); err != nil {
		return err
	}
	return s.accounts().InsertOne(ctx, document(a))
}

// FinalizeRegistration clears the provisional bootstrap marker once cross-leaf profile seeding succeeds.
func (s *Store) FinalizeRegistration(ctx context.Context, accountID string) error {
	if err := s.requireTransaction(ctx); err != nil {
		return err
	}
	res, err := s.accounts().UpdateOne(
		ctx,
		datastore.Eq("UUID", accountID),
		datastore.NewMutation().Set("userDataBootstrapHint", ""),
		false,
	)
	if err != nil {
		return err
	}
	if res.Matched != 1 {
		return absentAccount{datastore.ErrNotFound}
	}
	return nil
}

// FindStaleBootstrapByEmail inspects whether an interrupted mid-flight registration left a stale provisional row.
func (s *Store) FindStaleBootstrapByEmail(ctx context.Context, email string, nowMillis int64) (accountID string, uid int64, inviteCode string, found bool, err error) {
	var account document
	err = s.accounts().FindOne(ctx, datastore.Eq("emailLowerCase", strings.ToLower(email)), datastore.FindOneOptions{}, &account)
	if errors.Is(err, datastore.ErrNotFound) {
		return "", 0, "", false, nil
	}
	if err != nil || !isPendingBootstrap(account.Hint) {
		return "", 0, "", false, err
	}
	if nowMillis > 0 && account.Created > nowMillis-StaleBootstrapWindowMillis {
		return "", 0, "", false, nil
	}
	var resolvedUID int64
	if account.UID != nil {
		resolvedUID = *account.UID
	}
	return account.UUID, resolvedUID, strings.TrimPrefix(account.Hint, BootstrapHintPrefix), true, nil
}

// RollbackRegistration removes a newly created account and its initial sessions
// when a downstream step of the cross-domain registration saga fails.
func (s *Store) RollbackRegistration(ctx context.Context, accountID string) error {
	if accountID == "" {
		return nil
	}
	opCtx := s.store.DetachTx(context.WithoutCancel(ctx))
	_, rErr := s.refreshTokens().DeleteMany(opCtx, datastore.Eq("accountId", accountID))
	_, sErr := s.sessions().DeleteMany(opCtx, datastore.Eq("accountId", accountID))
	_, aErr := s.accounts().DeleteOne(opCtx, datastore.Eq("UUID", accountID))
	s.invalidateAccountSessions(opCtx, accountID)
	if aErr != nil {
		return aErr
	}
	if sErr != nil {
		return sErr
	}
	return rErr
}
