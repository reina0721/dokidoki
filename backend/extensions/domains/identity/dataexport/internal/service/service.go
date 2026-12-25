package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/internal/worker"
)

const (
	ExportCooldown    = 24 * time.Hour
	DownloadURLTTL    = 5 * time.Minute
	PasswordLength    = 20
	MaxJobAttempts    = 3
	passwordAlphabet  = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
)

// Service orchestrates personal data export requests, listings, and short-TTL signed downloads.
type Service struct {
	Store     api.Store
	Enqueuer  jobs.Enqueuer
	Objects   objectstore.Store
	Admission admission.Policy
	Audit     audit.Recorder
	Clock     clock.Source
	Random    io.Reader
}

// CreatedExport returns the initial export state plus the one-time plaintext archive password.
type CreatedExport struct {
	ExportID            string
	Status              string
	ArchivePassword     string
	ArchivePasswordHint string
	RequestedAt         int64
}

// DownloadGrant carries a short-lived signed download URL and archive metadata.
type DownloadGrant struct {
	DownloadURL   string
	ExpiresAt     int64
	FileSizeBytes int64
}

// CooldownError indicates the user must wait before creating another export.
type CooldownError struct {
	RetryAfterSeconds int
}

func (e CooldownError) Error() string { return "data export cooldown active" }

// RateLimitError indicates admission throttling with Retry-After seconds.
type RateLimitError struct {
	RetryAfterSeconds int
}

func (e RateLimitError) Error() string { return "data export rate limited" }

// RequestExport creates a queued export record, enqueues async packaging, and returns the one-time password.
func (s Service) RequestExport(ctx context.Context, accountID string) (CreatedExport, error) {
	event := audit.Event{
		Action:  audit.Define("dataexport.request"),
		Actor:   audit.UUID(accountID),
		Outcome: audit.Unconfirmed,
	}
	defer func() {
		_ = audit.Emit(ctx, s.Audit, event) // Audit emission is best-effort and must not alter committed export requests.
	}()

	if s.Store == nil {
		event.Outcome = audit.Failed
		return CreatedExport{}, api.ErrStoreUnavailable
	}
	if s.Enqueuer == nil {
		event.Outcome = audit.Failed
		return CreatedExport{}, jobs.ErrUnavailable
	}

	release, ok, retryAfter := admission.BeginWithRetry(ctx, s.Admission, admission.Guarded, admission.VerifiedUUID(accountID))
	if !ok {
		event.Outcome = audit.Denied
		return CreatedExport{}, RateLimitError{RetryAfterSeconds: retryAfter}
	}
	defer release()

	now := clock.Now(s.Clock).UTC()
	cutoff := now.Add(-ExportCooldown).UnixMilli()
	if blocking, found, err := s.Store.FindBlockingExport(ctx, accountID, cutoff); err != nil {
		event.Outcome = audit.Failed
		return CreatedExport{}, err
	} else if found {
		event.Outcome = audit.Denied
		event.Object = audit.Ref("data_export", blocking.ExportID)
		return CreatedExport{}, CooldownError{RetryAfterSeconds: computeCooldownRetry(blocking.RequestedAt, now)}
	}

	rng := entropy.Reader(s.Random)
	exportID, err := entropy.UUIDv7At(rng, now)
	if err != nil {
		event.Outcome = audit.Failed
		return CreatedExport{}, err
	}
	event.Object = audit.Ref("data_export", exportID)

	password, err := generateArchivePassword(rng, PasswordLength)
	if err != nil {
		event.Outcome = audit.Failed
		return CreatedExport{}, err
	}
	hint := maskPasswordHint(password)

	rec := api.ExportRecord{
		ExportID:            exportID,
		AccountID:           accountID,
		Status:              api.StatusQueued,
		ArchivePasswordHint: hint,
		RequestedAt:         now.UnixMilli(),
	}
	if err := s.Store.Create(ctx, rec); err != nil {
		event.Outcome = audit.WriteFailure(err)
		return CreatedExport{}, err
	}

	payloadBytes, err := json.Marshal(worker.PackagePayload{
		ExportID:        exportID,
		AccountID:       accountID,
		ArchivePassword: password,
	})
	if err != nil {
		_ = s.Store.MarkFailed(ctx, exportID, "enqueue_failed") // Marking export failed so user is not blocked by cooldown.
		event.Outcome = audit.Failed
		return CreatedExport{}, err
	}

	if _, err := s.Enqueuer.Enqueue(ctx, jobs.Request{
		Queue:       jobs.QueueGeneral,
		Kind:        worker.JobKindPackage,
		DedupeKey:   "dataexport:" + exportID,
		Payload:     payloadBytes,
		MaxAttempts: MaxJobAttempts,
	}); err != nil {
		_ = s.Store.MarkFailed(ctx, exportID, "enqueue_failed") // Marking export failed so user is not blocked by cooldown.
		event.Outcome = audit.Failed
		return CreatedExport{}, err
	}

	event.Outcome = audit.Succeeded
	return CreatedExport{
		ExportID:            exportID,
		Status:              api.StatusQueued,
		ArchivePassword:     password,
		ArchivePasswordHint: hint,
		RequestedAt:         rec.RequestedAt,
	}, nil
}

// ListExports returns a page of export records owned by accountID ordered newest first.
func (s Service) ListExports(ctx context.Context, accountID string, skip, limit int64) (api.ListResult, error) {
	if s.Store == nil {
		return api.ListResult{}, api.ErrStoreUnavailable
	}
	return s.Store.ListByAccount(ctx, accountID, skip, limit)
}

// CooldownStatus reports whether an account is currently blocked by the 24h export cooldown.
func (s Service) CooldownStatus(ctx context.Context, accountID string) (bool, int64, error) {
	if s.Store == nil {
		return false, 0, api.ErrStoreUnavailable
	}
	now := clock.Now(s.Clock).UTC()
	cutoff := now.Add(-ExportCooldown).UnixMilli()
	blocking, found, err := s.Store.FindBlockingExport(ctx, accountID, cutoff)
	if err != nil {
		return false, 0, err
	}
	if !found {
		return false, 0, nil
	}
	endsAt := time.UnixMilli(blocking.RequestedAt).Add(ExportCooldown).UnixMilli()
	return true, endsAt, nil
}

// AdminResetCooldown clears the 24h export cooldown for targetAccountID on behalf of an administrator.
func (s Service) AdminResetCooldown(ctx context.Context, actorAccountID, targetAccountID string) (int64, error) {
	event := audit.Event{
		Action:  audit.Define("dataexport.admin.cooldown.reset"),
		Actor:   audit.UUID(actorAccountID),
		Object:  audit.Ref("account", targetAccountID),
		Outcome: audit.Unconfirmed,
	}
	defer func() {
		_ = audit.Emit(ctx, s.Audit, event)
	}()
	if s.Store == nil {
		event.Outcome = audit.Failed
		return 0, api.ErrStoreUnavailable
	}
	cutoff := clock.Now(s.Clock).UTC().Add(-ExportCooldown).UnixMilli()
	cleared, err := s.Store.ClearCooldown(ctx, targetAccountID, cutoff)
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		return 0, err
	}
	event.Outcome = audit.Succeeded
	return cleared, nil
}

// GetDownloadGrant verifies ownership and archive readiness/expiry, then issues a 5-minute presigned download URL.
func (s Service) GetDownloadGrant(ctx context.Context, accountID, exportID string) (DownloadGrant, error) {
	event := audit.Event{
		Action:  audit.Define("dataexport.download"),
		Actor:   audit.UUID(accountID),
		Object:  audit.Ref("data_export", exportID),
		Outcome: audit.Unconfirmed,
	}
	defer func() {
		_ = audit.Emit(ctx, s.Audit, event) // Audit emission is best-effort and must not alter issued download grants.
	}()

	if !validExportID(exportID) {
		event.Outcome = audit.Denied
		return DownloadGrant{}, api.ErrInvalidExportID
	}
	if s.Store == nil {
		event.Outcome = audit.Failed
		return DownloadGrant{}, api.ErrStoreUnavailable
	}
	if s.Objects == nil {
		event.Outcome = audit.Failed
		return DownloadGrant{}, objectstore.ErrUnavailable
	}

	rec, found, err := s.Store.FindByID(ctx, exportID)
	if err != nil {
		event.Outcome = audit.Failed
		return DownloadGrant{}, err
	}
	if !found || rec.AccountID != accountID {
		event.Outcome = audit.Denied
		return DownloadGrant{}, api.ErrNotFound
	}

	now := clock.Now(s.Clock).UTC()
	switch rec.Status {
	case api.StatusQueued, api.StatusProcessing:
		event.Outcome = audit.Denied
		return DownloadGrant{}, api.ErrNotReady
	case api.StatusFailed:
		event.Outcome = audit.Denied
		return DownloadGrant{}, api.ErrFailed
	case api.StatusExpired:
		event.Outcome = audit.Denied
		return DownloadGrant{}, api.ErrExpired
	case api.StatusReady:
		if rec.ExpiresAt == nil || now.UnixMilli() >= *rec.ExpiresAt || rec.ObjectKey == "" {
			event.Outcome = audit.Denied
			return DownloadGrant{}, api.ErrExpired
		}
	default:
		event.Outcome = audit.Failed
		return DownloadGrant{}, api.ErrNotReady
	}

	disposition := fmt.Sprintf("attachment; filename=\"dokidoki-export-%s.zip\"", rec.ExportID)
	grant, err := s.Objects.PresignGet(ctx, objectstore.PresignInput{
		Key:                rec.ObjectKey,
		Expires:            DownloadURLTTL,
		ContentType:        "application/zip",
		ContentDisposition: disposition,
	})
	if err != nil {
		event.Outcome = audit.Failed
		return DownloadGrant{}, err
	}

	expiresAt := grant.ExpiresAt.UnixMilli()
	if grant.ExpiresAt.IsZero() {
		expiresAt = now.Add(DownloadURLTTL).UnixMilli()
	}

	event.Outcome = audit.Succeeded
	return DownloadGrant{
		DownloadURL:   grant.URL,
		ExpiresAt:     expiresAt,
		FileSizeBytes: rec.FileSizeBytes,
	}, nil
}

func computeCooldownRetry(requestedAt int64, now time.Time) int {
	unlockAt := time.UnixMilli(requestedAt).Add(ExportCooldown)
	rem := unlockAt.Sub(now)
	if rem <= 0 {
		return 60
	}
	secs := int(math.Ceil(rem.Seconds()))
	if secs < 1 {
		return 1
	}
	return secs
}

func generateArchivePassword(r io.Reader, length int) (string, error) {
	const alphaLen = len(passwordAlphabet)
	const maxByte = 256 - (256 % alphaLen)
	out := make([]byte, 0, length)
	var buf [64]byte
	for len(out) < length {
		n, err := io.ReadFull(r, buf[:])
		if err != nil && n == 0 {
			return "", err
		}
		for i := 0; i < n && len(out) < length; i++ {
			if int(buf[i]) >= maxByte {
				continue
			}
			out = append(out, passwordAlphabet[int(buf[i])%alphaLen])
		}
	}
	return string(out), nil
}

func maskPasswordHint(password string) string {
	if len(password) <= 4 {
		return strings.Repeat("*", len(password))
	}
	return password[:2] + strings.Repeat("*", len(password)-4) + password[len(password)-2:]
}

func validExportID(id string) bool {
	if len(id) < 8 || len(id) > 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		isLower := c >= 'a' && c <= 'z'
		isUpper := c >= 'A' && c <= 'Z'
		isDigit := c >= '0' && c <= '9'
		if !isLower && !isUpper && !isDigit && c != '-' && c != '_' {
			return false
		}
	}
	return true
}
