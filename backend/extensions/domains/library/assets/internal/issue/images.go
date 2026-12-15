package issue

import (
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/naming"
)

type Images struct {
	Clock        clock.Source
	Random       io.Reader
	Objects      objectstore.Store
	Adapter      api.ImageAdapter
	Journal      api.Journal
	UploadPolicy func() quota.UploadPolicy
	Tier         api.TierResolver
}

func (s Images) policy() quota.UploadPolicy {
	if s.UploadPolicy != nil {
		return s.UploadPolicy()
	}
	return quota.DefaultUploadPolicy()
}

func (s Images) AvatarUpload(ctx context.Context, uid int64) (string, string, error) {
	return s.sign(ctx, "avatar", strconv.FormatInt(uid, 10), naming.Avatar(uid))
}

func (s Images) VideoCover(ctx context.Context, uid int64) (string, string, error) {
	return s.sign(ctx, "video-cover", strconv.FormatInt(uid, 10), naming.VideoCover(uid))
}

func (s Images) GroupCover(ctx context.Context, id string) (string, string, error) {
	return s.sign(ctx, "group-cover", id, naming.GroupCover(id))
}

func (s Images) sign(ctx context.Context, purpose, owner, prefix string) (string, string, error) {
	useExternalAdapter := false
	var adapterCheckErr error
	if s.Adapter != nil {
		adapterCheckErr = s.Adapter.CheckImage(ctx)
		if adapterCheckErr == nil {
			useExternalAdapter = true
		} else if ctx.Err() != nil {
			return "", "", adapterCheckErr
		}
	}
	if !useExternalAdapter && s.Objects == nil {
		if adapterCheckErr != nil {
			return "", "", adapterCheckErr
		}
		return "", "", objectstore.ErrUnavailable
	}

	pol := s.policy()
	ttlSec := pol.DirectSignTTLSeconds
	if ttlSec <= 0 {
		ttlSec = 660
	}
	ttl := time.Duration(ttlSec) * time.Second
	now := clock.Now(s.Clock).UTC()
	expiry := now.Add(ttl)
	name, err := naming.Name(prefix, now, entropy.Reader(s.Random))
	if err != nil {
		return "", "", errors.New("Images direct upload unavailable")
	}
	if name == "" || len(name) > 512 || strings.ContainsAny(name, "/?#\\") || now.IsZero() || !expiry.After(now) {
		return "", "", errors.New("invalid upload reservation")
	}

	tier, owners := s.Tier.ResolveIdentity(ctx, owner)
	var maxBytes, dailyBytes int64
	if eff, ok := pol.ResolveForTier(purpose, tier); ok {
		if eff.MaxFileBytes > 0 {
			maxBytes = eff.MaxFileBytes
		}
		dailyBytes = eff.DailyQuotaBytes
	}
	var declared *int64
	if maxBytes > 0 {
		declared = &maxBytes
	}

	r := api.Reservation{ID: name, Name: name, Owner: owner, Purpose: purpose, DeclaredBytes: declared, Created: now, Expires: expiry}
	if err = reserveWithDailyQuota(ctx, s.Journal, r, owners, dailyBytes); err != nil {
		return "", "", err
	}

	var (
		destination string
		signErr     error
	)
	if useExternalAdapter {
		destination, signErr = s.Adapter.SignImage(ctx, name, expiry)
	} else {
		pg, pErr := s.Objects.PresignPut(ctx, objectstore.PresignInput{
			Key:      name,
			Expires:  ttl,
			MaxBytes: maxBytes,
		})
		signErr = pErr
		if pErr == nil {
			destination = pg.URL
			effectiveMode := strings.TrimSpace(pg.TransportMode)
			if effectiveMode == "" {
				effectiveMode = objectstore.NormalizeTransportMode(pol.UploadTransportMode)
			}
			if effectiveMode == objectstore.TransportProxy && pg.RelayURL != "" {
				destination = pg.RelayURL
			}
		}
	}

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

func reserveWithDailyQuota(ctx context.Context, journal api.Journal, r api.Reservation, owners []string, dailyQuotaBytes int64) error {
	if qj, ok := journal.(api.DailyQuotaJournal); ok {
		return qj.ReserveWithinDailyQuota(ctx, r, owners, dailyQuotaBytes)
	}
	if dailyQuotaBytes > 0 && r.DeclaredBytes != nil && *r.DeclaredBytes > dailyQuotaBytes {
		return api.NewDailyQuotaError(ctx)
	}
	return journal.Reserve(ctx, r)
}

func abortReservation(ctx context.Context, journal any, id string) {
	qj, ok := journal.(api.DailyQuotaJournal)
	if !ok || strings.TrimSpace(id) == "" {
		return
	}
	recorded, stop := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer stop()
	_ = qj.AbortReservation(recorded, id) // Best-effort reservation status cleanup after abort or quota rejection.
}

func purgeOversizedObject(ctx context.Context, objects objectstore.Store, key string) {
	if objects == nil || strings.TrimSpace(key) == "" {
		return
	}
	delCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer stop()
	_ = objects.DeleteObject(delCtx, key) // Immediate purge of stored object exceeding declared or tier size limit.
}
