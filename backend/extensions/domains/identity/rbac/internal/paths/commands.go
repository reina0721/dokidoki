package paths

import (
	"context"
	"io"

	"github.com/google/uuid"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/result"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
)

type Commands interface {
	CreatePath(context.Context, store.RBACPath) (store.RBACPath, error)
	DeletePath(context.Context, string) error
}

type Input struct {
	Path                     string
	Type, Color, Description *string
}

func CreatePath(s Commands, ctx context.Context, actor string, in Input, wall clock.Source, bytes io.Reader) result.Decision {
	if in.Path == "" {
		return result.Decision{Disposition: audit.Denied, Code: result.PathMissing}
	}
	now := clock.Now(wall).UnixMilli()
	id, err := uuid.NewRandomFromReader(entropy.Reader(bytes))
	if err != nil {
		return result.Decision{Disposition: audit.Failed, Cause: err, Code: result.PathIDUnavailable}
	}
	path := store.RBACPath{UUID: id.String(), Path: in.Path, Type: in.Type, Color: in.Color, Description: in.Description, Created: now, Edited: now, Creator: actor, Editor: actor}
	created, err := s.CreatePath(ctx, path)
	if err != nil {
		return result.Decision{Disposition: audit.WriteFailure(err), Cause: err, Code: result.PathWriteFailed}
	}
	assigned := false
	created.IsAssignedOnce = &assigned
	return result.Decision{Disposition: audit.Succeeded, Code: result.PathCreated, Path: &created}
}

func DeletePath(s Commands, ctx context.Context, _ string, in Input) result.Decision {
	resp := result.Decision{}
	var err error
	resp.Disposition = audit.Unconfirmed
	if repository, ok := s.(interface {
		DeletePathMatched(context.Context, string) (bool, error)
	}); ok {
		var matched bool
		matched, err = repository.DeletePathMatched(ctx, in.Path)
		resp.Disposition = audit.Unchanged
		if matched {
			resp.Disposition = audit.Succeeded
		}
	} else {
		err = s.DeletePath(ctx, in.Path)
	}
	switch {
	case fault.Is(err, store.ErrRBACAssigned):
		resp.Disposition = audit.Denied
		resp.Code = result.PathAssigned
	case err != nil:
		resp.Disposition = audit.WriteFailure(err)
		resp.Cause, resp.Code = err, result.PathDeleteFailed
	default:
		resp.Code = result.PathDeleted
	}
	return resp
}
