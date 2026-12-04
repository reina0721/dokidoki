package issue

import (
	"context"
	"encoding/hex"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
)

type Images struct {
	Adapter media.ImageIssuer
	Clock   clock.Source
	Random  io.Reader
	Journal api.Journal
}

func (s Images) AvatarUpload(ctx context.Context, uid int64) (string, string, error) {
	return s.sign(ctx, "avatar", strconv.FormatInt(uid, 10))
}
func (s Images) VideoCover(ctx context.Context, uid int64) (string, string, error) {
	return s.sign(ctx, "video-cover", strconv.FormatInt(uid, 10))
}
func (s Images) GroupCover(ctx context.Context, id string) (string, string, error) {
	return s.sign(ctx, "group-cover", id)
}
func (s Images) sign(ctx context.Context, purpose, owner string) (string, string, error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	prefix := purpose
	if purpose == "group-cover" {
		prefix = "feed-group-cover"
	}
	now := clock.Now(s.Clock).UTC()
	expiry := now.Add(660 * time.Second)
	var nonce [16]byte
	_, err := io.ReadFull(entropy.Reader(s.Random), nonce[:])
	name := prefix + "-" + owner + "-" + hex.EncodeToString(nonce[:]) + "-" + strconv.FormatInt(now.UnixMilli(), 10)
	if err != nil {
		return "", "", err
	}
	if owner == "" || len(name) > 512 || strings.ContainsAny(name, "/?#\\") || now.IsZero() || !expiry.After(now) {
		return "", "", errors.New("invalid upload reservation")
	}
	r := api.Reservation{ID: name, Name: name, Owner: owner, Purpose: purpose, Created: now, Expires: expiry}
	if err = s.Journal.Reserve(ctx, r); err != nil {
		return "", "", err
	}
	destination, signErr := s.Adapter.IssueImage(ctx, media.ImageTicket{AssetName: name, ExpiresAt: expiry})
	issued := signErr == nil && destination != ""
	if err = finish(ctx, s.Journal, r.ID, issued); err != nil {
		return "", "", err
	}
	if signErr != nil {
		return "", "", signErr
	}
	if !issued {
		return "", "", errors.New("missing upload destination")
	}
	return destination, name, nil
}

// A dropped HTTP client must not erase an observed outcome. Only this bounded
// journal entry can outlive the request; the signer always owns the caller's cancellation.
func finish(ctx context.Context, journal api.Journal, id string, issued bool) error {
	recorded, stop := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer stop()
	return journal.Finish(recorded, id, issued)
}
