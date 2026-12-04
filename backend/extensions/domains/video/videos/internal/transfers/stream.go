package transfers

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"strconv"
)

type DecimalReader interface{ DecimalPrefix(string) (int64, bool) }
type OwnedCreator interface {
	ReserveSession(context.Context, int64, *int64, media.OpenSession) (media.Session, error)
}
type Stream struct {
	Owned   OwnedCreator
	Creator media.ResumableUpload
	Numbers DecimalReader
}

// ReserveFor performs the historical decimal-prefix conversion at the TUS edge.
func (s Stream) ReserveFor(ctx context.Context, owner *int64, rawLength, metadata string) (string, error) {
	if owner == nil {
		return "", errors.New("missing upload subject")
	}
	var bytes *int64
	length := "NaN"
	if n, ok := s.Numbers.DecimalPrefix(rawLength); ok {
		length = strconv.FormatInt(n, 10)
		if n >= 0 {
			bytes = &n
		}
	}
	session, err := s.Owned.ReserveSession(ctx, *owner, bytes, s.Creator.ForTUS(media.TUSCreation{Length: length, Metadata: metadata}))
	return session.Destination, err
}
