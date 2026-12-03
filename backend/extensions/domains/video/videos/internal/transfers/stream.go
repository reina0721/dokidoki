package transfers

import (
	"context"
	"errors"
	"strconv"
)

type UploadRequest = struct{ Length, Metadata string }
type UploadGrant = struct{ Location string }
type Creator interface {
	Reserve(context.Context, UploadRequest) (UploadGrant, error)
}

type DecimalReader interface {
	DecimalPrefix(string) (int64, bool)
}

type OwnedCreator interface {
	ReserveFor(context.Context, int64, string, string) (string, error)
}
type Stream struct {
	Owned   OwnedCreator
	Creator Creator
	Numbers DecimalReader
}

// Reserve passes the historical decimal length and the untouched TUS metadata
// to the provider once. The calling request owns cancellation.
func (s Stream) Reserve(ctx context.Context, rawLength, metadata string) (string, error) {
	return s.reserve(ctx, nil, rawLength, metadata)
}
func (s Stream) reserve(ctx context.Context, owner *int64, rawLength, metadata string) (string, error) {
	length := "NaN"
	if n, ok := s.Numbers.DecimalPrefix(rawLength); ok {
		length = strconv.FormatInt(n, 10)
	}
	if s.Owned != nil {
		if owner == nil {
			return "", errors.New("missing upload subject")
		}
		return s.Owned.ReserveFor(ctx, *owner, length, metadata)
	}
	grant, err := s.Creator.Reserve(ctx, UploadRequest{Length: length, Metadata: metadata})
	return grant.Location, err
}

func (s Stream) ReserveFor(ctx context.Context, owner *int64, length, metadata string) (string, error) {
	return s.reserve(ctx, owner, length, metadata)
}
