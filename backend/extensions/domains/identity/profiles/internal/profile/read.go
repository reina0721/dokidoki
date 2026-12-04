package profile

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
)

type Store interface {
	PublicProfile(context.Context, int64, string, string) (Fields, Visibility, error)
	Exists(context.Context, int64) (bool, error)
	SaveUpdatedProfile(context.Context, string, int64, Fields) (Fields, error)
}
type Service struct {
	Views    api.Composite
	Clock    clock.Source
	Names    api.Names
	Store    Store
	Accounts identity.Accounts
}

func (s Service) Self(ctx context.Context, uuid, token string) Outcome {
	if uuid == "" || token == "" {
		return Outcome{Code: SelfCredentialsMissing}
	}
	row, uid, hint, found, err := s.Views.SelfProfile(ctx, uuid, token)
	if err != nil {
		return Outcome{Cause: err, Code: SelfReadFailed}
	}
	if !found {
		return Outcome{Code: SelfSessionDenied}
	}
	return Outcome{Code: SelfRead, Document: RowFields(row), RefreshUID: uid, RefreshHint: hint}
}

func (s Service) Bootstrap(ctx context.Context, uid int64, hint string) Outcome {
	if hint == "" {
		return Outcome{Code: BootstrapHintMissing}
	}
	row, found, err := s.Views.BootstrapProfile(ctx, uid, hint)
	if err != nil {
		return Outcome{Cause: err, Code: BootstrapReadFailed}
	}
	if !found {
		return Outcome{Code: BootstrapHintDenied}
	}
	return Outcome{Code: BootstrapRead, Document: RowFields(row)}
}

func (s Service) Public(ctx context.Context, uid int64, viewer, token string) Outcome {
	row, state, err := s.Store.PublicProfile(ctx, uid, viewer, token)
	out := Outcome{Visibility: &state}
	switch {
	case err != nil:
		out.Cause, out.Code = err, PublicReadFailed
	case state.Blocked && state.ByOther:
		out.Code = MutuallyBlocked
	case state.Blocked:
		out.Code = ViewerBlockedSubject
	default:
		out.Code = PublicRead
		out.Document = row
	}
	return out
}

func (s Service) Exists(ctx context.Context, uid int64, valid bool) Outcome {
	out := Outcome{Code: InvalidUID}
	if !valid || uid == 0 {
		return out
	}
	ok, err := s.Store.Exists(ctx, uid)
	if err != nil {
		out.Cause, out.Code = err, ExistsFailed
		return out
	}
	if ok {
		out.Code = ProfileExists
	} else {
		out.Code = ProfileMissing
	}
	return out
}

// Operations combines public, moderation, and settings commands consumed by the transport.
type Operations interface {
	Store
	Settings(context.Context, string) (Fields, error)
	SaveSettings(context.Context, string, int64, Fields) error
	Approve(context.Context, string) error
	SaveProfile(context.Context, string, int64, Fields) (Fields, error)
}
