package issue

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
)

type imagePlan struct {
	name   string
	calls  int
	cancel context.CancelFunc
}

func (*imagePlan) CheckImage(ctx context.Context) error { return ctx.Err() }
func (p *imagePlan) SignImage(ctx context.Context, name string, _ time.Time) (string, error) {
	p.name = name
	p.calls++
	if p.cancel != nil {
		p.cancel()
		return "", ctx.Err()
	}
	return "destination", nil
}

type observer struct {
	fail     bool
	start    api.Reservation
	endID    string
	issued   bool
	endError error
	bounded  bool
}

func (j *observer) Reserve(_ context.Context, r api.Reservation) error {
	j.start = r
	if j.fail {
		return errors.New("journal unavailable")
	}
	return nil
}
func (j *observer) Finish(ctx context.Context, id string, issued bool) error {
	j.endID = id
	j.issued = issued
	j.endError = ctx.Err()
	_, j.bounded = ctx.Deadline()
	return nil
}

func TestSignRequiresLocalReservationAndRecordsCanceledCall(t *testing.T) {
	for _, name := range []string{"group?bad", "https://local.invalid/?credential=sensitive"} {
		p, j := &imagePlan{name: name}, &observer{}
		_, _, err := (Images{Adapter: p, Journal: j}).GroupCover(t.Context(), name)
		if err == nil || j.start.ID != "" || p.calls != 0 {
			t.Fatal("untrusted name reached signer or journal")
		}
	}
	p, j := &imagePlan{name: "avatar-11"}, &observer{fail: true}
	_, _, err := (Images{Adapter: p, Journal: j}).AvatarUpload(t.Context(), 11)
	if err == nil || p.calls != 0 || j.endID != "" {
		t.Fatal("signer called before durable reservation")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p.cancel = cancel
	j.fail = false
	_, _, err = (Images{Adapter: p, Journal: j}).AvatarUpload(ctx, 11)
	if !errors.Is(err, context.Canceled) || p.calls != 1 || j.endID != p.name || j.issued || j.endError != nil || !j.bounded || j.start.Owner != "11" || j.start.Purpose != "avatar" {
		t.Fatal("canceled issuance lost its bounded unknown outcome")
	}
}
