package api_test

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"testing"
)

type draftStore struct {
	api.PublicationStore
	apply func(context.Context, int64, int64, string, api.Change, api.ApplyIndex) (bool, error)
}

func (s draftStore) ChangeIndex(ctx context.Context, id, actor int64, token string, change api.Change, apply api.ApplyIndex) (bool, error) {
	return s.apply(ctx, id, actor, token, change, apply)
}

type heldIndex struct{ publication.Index }

func TestRejectedFencePrecedesPublication(t *testing.T) {
	ctx := t.Context()
	failure := errors.New("lease superseded")
	checked := false
	store := draftStore{apply: func(tx context.Context, id, actor int64, token string, change api.Change, apply api.ApplyIndex) (bool, error) {
		if id != 81 || actor != 0 || token != "" || change != api.Reconcile || tx != ctx {
			t.Fatal("wrong reconciliation identity")
		}
		return false, apply(tx, api.IndexSource{}, true)
	}}
	err := (publication.Service{Index: heldIndex{}, Writes: store}).RestoreIndex(ctx, 81, func(tx context.Context) error { checked = tx == ctx; return failure })
	if !checked || !errors.Is(err, failure) {
		t.Fatal("rejected publication fence", err)
	}
}
