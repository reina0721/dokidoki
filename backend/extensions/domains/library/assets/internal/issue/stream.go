package issue

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"io"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
)

type Streams struct {
	Journal api.Journal
	Clock   clock.Source
	Random  io.Reader
}

// The historical protocol reveals the media identity only to the browser after
// upload. Location and client metadata are never treated as proof of ownership.
func (s Streams) ReserveSession(ctx context.Context, owner int64, size *int64, open media.OpenSession) (media.Session, error) {
	if open == nil || size != nil && *size < 0 {
		return media.Session{}, errors.New("invalid session request")
	}
	id, err := entropy.UUIDv4(s.Random)
	if err != nil {
		return media.Session{}, err
	}
	r := api.Reservation{ID: id, Owner: strconv.FormatInt(owner, 10), Purpose: "video-stream", Created: clock.Now(s.Clock), DeclaredBytes: size}
	if err = s.Journal.Reserve(ctx, r); err != nil {
		return media.Session{}, err
	}
	grant, callErr := open(ctx, media.UploadIntent{ReservationID: r.ID, Owner: r.Owner, Purpose: r.Purpose, DeclaredBytes: size})
	issued := callErr == nil && grant.Destination != ""
	if err = finish(ctx, s.Journal, id, issued); err != nil {
		return media.Session{}, err
	}
	if callErr != nil {
		return media.Session{}, callErr
	}
	if !issued {
		return media.Session{}, errors.New("missing upload destination")
	}
	return grant, nil
}
