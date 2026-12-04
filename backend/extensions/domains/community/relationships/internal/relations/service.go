package relations

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"math"
	"sync"
)

type Subject = struct {
	UUID string
	UID  *int64
}
type Accounts interface {
	ProfileAccount(context.Context, Subject, string) (string, int64, error)
	ValidSession(context.Context, Subject, string) (bool, error)
}
type Locks interface {
	LockSession(context.Context, string, string) (int64, func() error, error)
}
type Privacy interface {
	RelationshipPrivacy(context.Context, string) ([]struct{ Key, Visibility string }, error)
}
type WritePort interface {
	ReserveWrite(context.Context) error
	ChangeEdge(context.Context, string, string, bool, int64) error
}
type PagePort interface {
	AnyFollowing(context.Context, string, string) (bool, error)
	Stats(context.Context, string) (int64, int64, error)
	Window(context.Context, string, bool, int64, int64) (int64, []Row, error)
}
type Service struct {
	Clock     clock.Source
	Admission admission.Policy
	Tx        transaction.Transactor
	Accounts  Accounts
	Locks     Locks
	Privacy   Privacy
	Writes    WritePort
	Reader    PagePort
}

func (f *Service) Stats(ctx context.Context, target string) (int64, int64, error) {
	return f.Reader.Stats(ctx, target)
}
func (f *Service) List(ctx context.Context, target, viewer, token string, fans bool, page, size int64) (int64, []Row, error) {
	var total int64
	var rows []Row
	err := f.Tx.Within(ctx, func(tx context.Context) error {
		key := "follow"
		if fans {
			key = "fans"
		}
		ok, err := f.canView(tx, target, viewer, token, key)
		if err != nil {
			return err
		}
		if !ok {
			return ErrFollowPrivate
		}
		if page <= 0 || size <= 0 || page-1 > math.MaxInt64/size {
			return errors.New("invalid relationship page")
		}
		total, rows, err = f.Reader.Window(tx, target, fans, (page-1)*size, size)
		return err
	})
	return total, rows, err
}
func sessionError(err error) error {
	var reason interface{ AccountLockReason() string }
	if errors.As(err, &reason) && (reason.AccountLockReason() == "user" || reason.AccountLockReason() == "session") {
		return ErrInvalidSession
	}
	return err
}
func (f *Service) Target(ctx context.Context, uid int64) (string, error) {
	uuid, _, err := f.Accounts.ProfileAccount(ctx, Subject{UID: &uid}, "")
	absence, missing := fault.As[interface {
		error
		AccountAbsent() bool
	}](err)
	if missing && absence.AccountAbsent() || fault.Is(err, transaction.ErrNotFound) || (err == nil && uuid == "") {
		return "", ErrFollowTarget
	}
	return uuid, err
}

func (f *Service) Change(ctx context.Context, actor, token string, uid int64, remove bool) error {
	if actor == "" {
		return ErrInvalidSession
	}
	var allowRemoval func() bool
	if remove && f.Admission != nil {
		allowRemoval = sync.OnceValue(func() bool { return admission.AllowOrigin(ctx, f.Admission, admission.Guarded) })
	}
	return f.Tx.Within(ctx, func(tx context.Context) error {
		if err := f.Writes.ReserveWrite(tx); err != nil {
			return err
		}
		target, targetErr := f.Target(tx, uid)
		if target == actor {
			return ErrFollowSelf
		}
		_, restore, err := f.Locks.LockSession(tx, actor, token)
		if err != nil {
			return sessionError(err)
		}
		if targetErr != nil {
			return targetErr
		}
		if allowRemoval != nil && !allowRemoval() {
			return ErrOriginDenied
		}
		if err := f.Writes.ChangeEdge(tx, actor, target, remove, clock.Now(f.Clock).UnixMilli()); err != nil {
			return err
		}
		return restore()
	})
}
func (f *Service) canView(ctx context.Context, target, viewer, token, key string) (bool, error) {
	settings, err := f.Privacy.RelationshipPrivacy(ctx, target)
	absence, missing := fault.As[interface {
		error
		PrivacySettingsAbsent() bool
	}](err)
	if missing && absence.PrivacySettingsAbsent() || fault.Is(err, transaction.ErrNotFound) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	// The two identifiers can coexist in a persisted profile. A more
	// restrictive entry also wins over duplicates of the same spelling.
	const (
		public = iota
		following
		private
	)
	level := public
	for _, entry := range settings {
		if entry.Key != "privacy."+key && entry.Key != "privary."+key {
			continue
		}
		switch entry.Visibility {
		case "public":
		case "following":
			level = max(level, following)
		default:
			level = private
		}
	}
	if level == public {
		return true, nil
	}
	ok, err := f.Accounts.ValidSession(ctx, Subject{UUID: viewer}, token)
	if err != nil || !ok {
		return false, err
	}
	if viewer == target {
		return true, nil
	}
	if level != following {
		return false, nil
	}
	return f.Reader.AnyFollowing(ctx, viewer, target)
}
