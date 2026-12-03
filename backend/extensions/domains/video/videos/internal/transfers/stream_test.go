package transfers

import (
	"context"
	"errors"
	"testing"
)

type lengthParser struct{}

func (lengthParser) DecimalPrefix(s string) (int64, bool) { return 123, s == "123bytes" }

type reservation func(context.Context, string, string) (string, error)

func (f reservation) Reserve(ctx context.Context, in UploadRequest) (UploadGrant, error) {
	loc, err := f(ctx, in.Length, in.Metadata)
	return UploadGrant{Location: loc}, err
}

func TestReserveMakesOneRequestWithTheOriginalContextAndMetadata(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{{"123bytes", "123"}, {"malformed", "NaN"}} {
		t.Run(tc.want, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			const rawMetadata = "name ZXhhbXBsZQ==,expiry MQ=="
			calls := 0
			service := Stream{Numbers: lengthParser{}, Creator: reservation(func(got context.Context, length, metadata string) (string, error) {
				calls++
				if got != ctx || length != tc.want || metadata != rawMetadata {
					t.Fatalf("unexpected upstream arguments: %v %q %q", got.Err(), length, metadata)
				}
				return "", got.Err()
			})}
			if _, err := service.Reserve(ctx, tc.raw, rawMetadata); !errors.Is(err, context.Canceled) || calls != 1 {
				t.Fatalf("calls %d, error %v", calls, err)
			}
		})
	}
}
