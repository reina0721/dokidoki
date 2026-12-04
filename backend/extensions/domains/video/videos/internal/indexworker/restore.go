package indexworker

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
)

type Truth interface {
	ReadAuthoritative(context.Context, int64) (api.IndexSource, bool, error)
}
type ProjectionRestorer struct {
	Truth    Truth
	Boundary transaction.Boundary
	Index    publication.Index
}

func (r ProjectionRestorer) RestoreIndex(ctx context.Context, id int64, check func(context.Context) error) error {
	var source api.IndexSource
	var publish bool
	err := r.Boundary.OwnCommit(ctx, func(tx context.Context) error {
		var e error
		source, publish, e = r.Truth.ReadAuthoritative(tx, id)
		if e != nil {
			return e
		}
		return check(tx)
	})
	if err != nil {
		return beforeProjection{err}
	}
	if publish && source.EncodingError != nil {
		return beforeProjection{source.EncodingError}
	}
	return publication.SyncIndex(ctx, r.Index, id, source, publish)
}

type beforeProjection struct{ error }

func (e beforeProjection) Unwrap() error { return e.error }
