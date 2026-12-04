package transfers

import (
	"context"
	"errors"
)

type UploadRequest = struct {
	ByteCount *int64
	Metadata  string
}
type DecimalReader interface {
	DecimalPrefix(string) (int64, bool)
}
type OwnedCreator interface {
	ReserveFor(context.Context, int64, UploadRequest) (string, error)
}
type Stream struct {
	Owned   OwnedCreator
	Numbers DecimalReader
}

func (s Stream) ReserveFor(ctx context.Context, owner *int64, length, metadata string) (string, error) {
	if owner == nil {
		return "", errors.New("missing upload subject")
	}
	request := UploadRequest{Metadata: metadata}
	if n, ok := s.Numbers.DecimalPrefix(length); ok {
		request.ByteCount = &n
	}
	return s.Owned.ReserveFor(ctx, *owner, request)
}
