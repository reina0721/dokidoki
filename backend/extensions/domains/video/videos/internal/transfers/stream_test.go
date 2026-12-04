package transfers

import (
	"context"
	"errors"
	"strconv"
	"testing"
)

type lengthParser struct{}

func (lengthParser) DecimalPrefix(s string) (int64, bool) { return 123, s == "123bytes" }

type reservation func(context.Context, int64, UploadRequest) (string, error)

func (f reservation) ReserveFor(ctx context.Context, owner int64, in UploadRequest) (string, error) {
	return f(ctx, owner, in)
}

func TestReserveMakesOneRequestWithTheOriginalContextAndMetadata(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{{"123bytes", "123"}, {"malformed", "NaN"}} {
		t.Run(tc.want, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			const rawMetadata = "name ZXhhbXBsZQ==,expiry MQ=="
			calls := 0
			service := Stream{Numbers: lengthParser{}, Owned: reservation(func(got context.Context, owner int64, request UploadRequest) (string, error) {
				calls++
				length := "NaN"
				if request.ByteCount != nil {
					length = strconv.FormatInt(*request.ByteCount, 10)
				}
				if owner != 13 || got != ctx || length != tc.want || request.Metadata != rawMetadata {
					t.Fatalf("unexpected upstream arguments: %v %q %q", got.Err(), length, request.Metadata)
				}
				return "", got.Err()
			})}
			if _, err := service.ReserveFor(ctx, new(int64(13)), tc.raw, rawMetadata); !errors.Is(err, context.Canceled) || calls != 1 {
				t.Fatalf("calls %d, error %v", calls, err)
			}
		})
	}
}
