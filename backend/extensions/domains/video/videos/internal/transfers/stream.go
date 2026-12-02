package transfers

import (
	"context"
	"strconv"
)

type Creator interface {
	Create(context.Context, string, string) (string, error)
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
	return s.Creator.Create(ctx, length, metadata)
}
