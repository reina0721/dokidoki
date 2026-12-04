package transfers

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"testing"
)

type lengthParser struct{}

func (lengthParser) DecimalPrefix(s string) (int64, bool) { return 123, s == "123bytes" }

type reservation func(context.Context, string, string) (string, error)

func (f reservation) ForTUS(in media.TUSCreation) media.OpenSession {
	return func(ctx context.Context, i media.UploadIntent) (media.Session, error) {
		loc, err := f(ctx, in.Length, in.Metadata)
		return media.Session{Destination: loc}, err
	}
}

type journal struct{}

func (journal) ReserveSession(ctx context.Context, owner int64, size *int64, open media.OpenSession) (media.Session, error) {
	return open(ctx, media.UploadIntent{ReservationID: "reservation", Owner: "7", DeclaredBytes: size, Purpose: "video-stream"})
}
func TestReserveMakesOneRequestWithTheOriginalContextAndMetadata(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{{"123bytes", "123"}, {"malformed", "NaN"}} {
		t.Run(tc.want, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			const rawMetadata = "name ZXhhbXBsZQ==,expiry MQ=="
			calls := 0
			service := Stream{Numbers: lengthParser{}, Owned: journal{}, Creator: reservation(func(got context.Context, length, metadata string) (string, error) {
				calls++
				if got != ctx || length != tc.want || metadata != rawMetadata {
					t.Fatalf("unexpected upstream arguments: %v %q %q", got.Err(), length, metadata)
				}
				return "", got.Err()
			})}
			owner := int64(7)
			if _, err := service.ReserveFor(ctx, &owner, tc.raw, rawMetadata); !errors.Is(err, context.Canceled) || calls != 1 {
				t.Fatalf("calls %d, error %v", calls, err)
			}
		})
	}
}
