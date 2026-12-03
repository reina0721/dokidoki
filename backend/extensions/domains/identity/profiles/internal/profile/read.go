package profile

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Store interface {
	Self(context.Context, string, string) (Fields, error)
	Bootstrap(context.Context, int64, string) (Fields, error)
	PublicProfile(context.Context, int64, string, string) (Fields, Visibility, error)
	Exists(context.Context, int64) (bool, error)
	SaveProfile(context.Context, string, int64, Fields) (Fields, error)
}
type Service struct {
	Clock    clock.Source
	Names    api.Names
	Store    Store
	Accounts identity.Accounts
}

func (s Service) Self(ctx context.Context, uuid, token string) Outcome {
	if uuid == "" || token == "" {
		return Outcome{Code: SelfCredentialsMissing}
	}
	row, err := s.Store.Self(ctx, uuid, token)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return Outcome{Cause: err, Code: SelfSessionDenied}
	}
	if err != nil {
		return Outcome{Cause: err, Code: SelfReadFailed}
	}
	return Outcome{Code: SelfRead, Document: row}
}

func (s Service) Bootstrap(ctx context.Context, uid int64, hint string) Outcome {
	if hint == "" {
		return Outcome{Code: BootstrapHintMissing}
	}
	row, err := s.Store.Bootstrap(ctx, uid, hint)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return Outcome{Cause: err, Code: BootstrapHintDenied}
	}
	if err != nil {
		return Outcome{Cause: err, Code: BootstrapReadFailed}
	}
	return Outcome{Code: BootstrapRead, Document: row}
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
