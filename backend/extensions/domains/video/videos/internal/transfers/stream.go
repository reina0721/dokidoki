package transfers

import (
	"context"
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

type Stream struct {
	Creator Creator
	Numbers DecimalReader
}

// Reserve passes the historical decimal length and the untouched TUS metadata
// to the provider once. The calling request owns cancellation.
func (s Stream) Reserve(ctx context.Context, rawLength, metadata string) (string, error) {
	length := "NaN"
	if n, ok := s.Numbers.DecimalPrefix(rawLength); ok {
		length = strconv.FormatInt(n, 10)
	}
	grant, err := s.Creator.Reserve(ctx, UploadRequest{Length: length, Metadata: metadata})
	return grant.Location, err
}
