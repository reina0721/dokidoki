package issue

import (
	"context"
	"errors"
	"io"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
)

type Request = struct {
	ByteCount *int64
	Metadata  string
}
type Grant = struct{ Destination string }
type StreamAdapter interface {
	Reserve(context.Context, Request) (Grant, error)
}
type Streams struct {
	Adapter StreamAdapter
	Journal api.Journal
	Clock   clock.Source
	Random  io.Reader
}

// The historical protocol reveals the media identity only to the browser after
// upload. Location and client metadata are never treated as proof of ownership.
func (s Streams) ReserveFor(ctx context.Context, owner int64, request Request) (string, error) {
	if request.ByteCount == nil || *request.ByteCount <= 0 {
		return "", api.ErrInvalidByteCount
	}
	id, err := entropy.UUIDv7(s.Random)
	if err != nil {
		return "", err
	}
	r := api.Reservation{ID: id, Owner: strconv.FormatInt(owner, 10), Purpose: "video-stream", Created: clock.Now(s.Clock), DeclaredBytes: request.ByteCount}
	if err := s.Journal.Reserve(ctx, r); err != nil {
		return "", err
	}
	grant, callErr := s.Adapter.Reserve(ctx, request)
	ok := callErr == nil && grant.Destination != ""
	if err := finish(ctx, s.Journal, r.ID, ok); err != nil {
		return "", err
	}
	if callErr != nil {
		return "", callErr
	}
	if !ok {
		return "", errors.New("missing upload destination")
	}
	return grant.Destination, nil
}
