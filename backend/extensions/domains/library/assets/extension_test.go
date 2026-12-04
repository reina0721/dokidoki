package assets_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
)

type caller struct{ name string }

func (*caller) CheckImage(ctx context.Context) error { return ctx.Err() }
func (c *caller) SignImage(_ context.Context, name string, _ time.Time) (string, error) {
	c.name = name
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
		prefix := tc.purpose + "-" + tc.owner + "-"
		if tc.purpose == "group-cover" {
			prefix = "feed-" + prefix
		}
		if err != nil || dest != "destination" || !strings.HasPrefix(name, prefix) || name != c.name || name != b.row.Name || !b.issued || b.row.Purpose != tc.purpose || b.row.Owner != tc.owner {
			t.Fatal("binding diverged", tc.purpose, err)
		}
	}
}
