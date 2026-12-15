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

type Request = struct {
	ByteCount *int64
	Metadata  string
}
type Grant = struct{ Destination string }
type StreamAdapter interface {
	Reserve(context.Context, Request) (Grant, error)
}
type Streams struct {
	Objects      objectstore.Store
	Adapter      StreamAdapter
	Journal      api.Journal
	Clock        clock.Source
	Random       io.Reader
	UploadPolicy func() quota.UploadPolicy
	Tier         api.TierResolver
}

func (s Streams) policy() quota.UploadPolicy {
	if s.UploadPolicy != nil {
		return s.UploadPolicy()
	}
	return quota.DefaultUploadPolicy()
}

// The historical protocol reveals the media identity only to the browser after
// upload. Location and client metadata are never treated as proof of ownership.
func (s Streams) ReserveFor(ctx context.Context, owner int64, request Request) (string, error) {
	if request.ByteCount == nil || *request.ByteCount <= 0 {
		return "", api.ErrInvalidByteCount
	}
	pol := s.policy()
	ownerStr := strconv.FormatInt(owner, 10)
	tier, owners := s.Tier.ResolveIdentity(ctx, ownerStr)
	var dailyBytes int64
	if eff, ok := pol.ResolveForTier("video-stream", tier); ok {
		if eff.MaxFileBytes > 0 && *request.ByteCount > eff.MaxFileBytes {
			return "", api.NewFileQuotaError(ctx)
		}
		dailyBytes = eff.DailyQuotaBytes
	}
	id, err := entropy.UUIDv7(s.Random)
	if err != nil {
		return "", err
	}
	now := clock.Now(s.Clock).UTC()
	r := api.Reservation{ID: id, Owner: ownerStr, Purpose: "video-stream", Created: now, DeclaredBytes: request.ByteCount}
	if err := reserveWithDailyQuota(ctx, s.Journal, r, owners, dailyBytes); err != nil {
		return "", err
	}

	var (
		destination string
		callErr     error
	)
	if s.Adapter != nil {
		grant, aErr := s.Adapter.Reserve(ctx, request)
		if aErr == nil && grant.Destination != "" {
			destination = grant.Destination
		} else {
			callErr = aErr
		}
	}
	if destination == "" && ctx.Err() == nil && s.Objects != nil {
		ttlSec := pol.DirectSignTTLSeconds
		if ttlSec <= 0 {
			ttlSec = 1800
		}
		ttl := time.Duration(ttlSec) * time.Second
		key, nErr := naming.Name("video-stream-"+ownerStr, now, entropy.Reader(s.Random))
		if nErr != nil {
			callErr = nErr
		} else {
			pg, pErr := s.Objects.PresignPut(ctx, objectstore.PresignInput{
				Key:      key,
				Expires:  ttl,
				MaxBytes: *request.ByteCount,
			})
			callErr = pErr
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
	} else if destination == "" && callErr == nil {
		callErr = objectstore.ErrUnavailable
	}

	ok := callErr == nil && destination != ""
	if err := finish(ctx, s.Journal, r.ID, ok); err != nil {
		return "", err
	}
	if callErr != nil {
		return "", callErr
	}
	if !ok {
		return "", errors.New("missing upload destination")
	}
	return destination, nil
}
