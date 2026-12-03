package issue

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
)

type Images struct {
	Adapter api.ImageAdapter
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
	name, now, expiry, err := s.Adapter.PlanImage(ctx, purpose, owner)
	if err != nil {
		return "", "", err
	}
	if name == "" || len(name) > 512 || strings.ContainsAny(name, "/?#\\") || now.IsZero() || !expiry.After(now) {
		return "", "", errors.New("invalid upload reservation")
	}
	r := api.Reservation{ID: name, Name: name, Owner: owner, Purpose: purpose, Created: now, Expires: expiry}
	if err = s.Journal.Reserve(ctx, r); err != nil {
		return "", "", err
	}
	destination, signErr := s.Adapter.SignImage(ctx, name, expiry)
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
