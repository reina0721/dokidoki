package assets_test

import (
	"context"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
)

type caller struct{ purpose, owner string }

func (c *caller) PlanImage(_ context.Context, purpose, owner string) (string, time.Time, time.Time, error) {
	c.purpose, c.owner = purpose, owner
	now := time.Unix(42, 0)
	return "planned-" + purpose, now, now.Add(time.Minute), nil
}
func (*caller) SignImage(context.Context, string, time.Time) (string, error) {
	return "destination", nil
}

type book struct {
	row    api.Reservation
	issued bool
}

func (b *book) Reserve(_ context.Context, r api.Reservation) error { b.row = r; return nil }
func (b *book) Finish(_ context.Context, id string, ok bool) error {
	b.issued = id == b.row.ID && ok
	return nil
}

func TestImageBindingsNamespaceOwnerAndPurpose(t *testing.T) {
	c, b := new(caller), new(book)
	in := assets.ImageInputs{Adapter: c, Journal: b}
	avatar, err := assets.BindAvatar(in)
	if err != nil {
		t.Fatal(err)
	}
	covers, err := assets.BindCovers(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		purpose, owner string
		call           func() (string, string, error)
	}{
		{"avatar", "17", func() (string, string, error) { return avatar.AvatarUpload(t.Context(), 17) }},
		{"video-cover", "17", func() (string, string, error) { return covers.Video.VideoCover(t.Context(), 17) }},
		{"group-cover", "actor", func() (string, string, error) { return covers.Group.GroupCover(t.Context(), "actor") }},
	} {
		b.issued = false
		dest, name, err := tc.call()
		if err != nil || dest != "destination" || name != "planned-"+tc.purpose || !b.issued || c.purpose != tc.purpose || b.row.Purpose != tc.purpose || c.owner != tc.owner || b.row.Owner != tc.owner {
			t.Fatal("binding diverged", tc.purpose, err)
		}
	}
}
