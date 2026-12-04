package assets_test

import (
	"bytes"
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
)

type caller struct{ ticket media.ImageTicket }

func (c *caller) IssueImage(_ context.Context, t media.ImageTicket) (string, error) {
	c.ticket = t
	return "destination", nil
}

type instant struct{}

func (instant) Now() time.Time { return time.Unix(42, 0) }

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
	in := assets.ImageInputs{Adapter: c, Journal: b, Clock: instant{}, Random: bytes.NewReader(make([]byte, 48))}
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
		prefix := tc.purpose
		if prefix == "group-cover" {
			prefix = "feed-group-cover"
		}
		want := prefix + "-" + tc.owner + "-" + strings.Repeat("0", 32) + "-42000"
		if err != nil || dest != "destination" || name != want || c.ticket.AssetName != want || !c.ticket.ExpiresAt.Equal(time.Unix(702, 0)) || !b.issued || b.row.Purpose != tc.purpose || b.row.Owner != tc.owner {
			t.Fatal("binding diverged", tc.purpose, err)
		}
	}
}
