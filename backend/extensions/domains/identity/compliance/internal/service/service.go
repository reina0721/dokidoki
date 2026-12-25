package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realname"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/compliance/api"
)

const (
	MinHeartbeatDeltaSeconds = 1
	MaxHeartbeatDeltaSeconds = 300
	MinExtendMinutes         = 1
	MaxExtendMinutes         = 120
	MinDailyLimitMinutes     = 1
	MaxDailyLimitMinutes     = 1440
)

// Settings configures optional HMAC peppering for identity document hashes.
type Settings struct {
	HashPepper string
}

// Service implements real-name KYC, Youth Mode management, data export, and account cleanup use cases.
type Service struct {
	Store     api.Store
	Realname  realname.Provider
	Admission admission.Policy
	Audit     audit.Recorder
	Clock     clock.Source
	Settings  Settings
}

// RealnameStatus is the masked real-name verification view returned to callers.
type RealnameStatus struct {
	Verified       bool
	Adult          bool
	BirthYearMonth string
	MaskedName     string
	MaskedDocument string
	VerifiedAt     int64
}

// VerifyRealnameInput carries identity document inputs for one-time KYC verification.
type VerifyRealnameInput struct {
	FullName       string
	DocumentType   string
	DocumentNumber string
}

// YouthModeStatus describes an account's current Youth Mode settings and live quota/lock status.
type YouthModeStatus struct {
	Enabled           bool
	CurfewStartHour   int
	CurfewEndHour     int
	DailyLimitMinutes int
	UsedSecondsToday  int
	RemainingSeconds  int
	Timezone          string
	ExtendedUntil     *int64
	Locked            bool
	LockReason        string
}

// UpdateYouthModeInput updates Youth Mode state and parameters with guardian PIN authorization.
type UpdateYouthModeInput struct {
	Enabled           bool
	Pin               string
	NewPin            string
	CurfewStartHour   *int
	CurfewEndHour     *int
	DailyLimitMinutes *int
	Timezone          string
}

// RateLimitError carries a bounded Retry-After seconds hint when admission throttles a caller.
type RateLimitError struct {
	RetryAfterSeconds int
}

func (e RateLimitError) Error() string { return "compliance operation rate limited" }

// GetRealnameStatus returns the masked real-name verification status for accountID.
func (s Service) GetRealnameStatus(ctx context.Context, accountID string) (RealnameStatus, error) {
	if s.Store == nil {
		return RealnameStatus{}, api.ErrStoreUnavailable
	}
	rec, found, err := s.Store.FindRealnameByAccount(ctx, accountID)
	if err != nil {
		return RealnameStatus{}, err
	}
	if !found {
		return RealnameStatus{Verified: false, Adult: false}, nil
	}
	return RealnameStatus{
		Verified:       true,
		Adult:          rec.IsAdult,
		BirthYearMonth: rec.BirthYearMonth,
		MaskedName:     rec.MaskedName,
		MaskedDocument: rec.MaskedDocument,
		VerifiedAt:     rec.VerifiedAt,
	}, nil
}

// VerifyRealname verifies an identity document via the configured KYC provider and stores only masked data + digest.
func (s Service) VerifyRealname(ctx context.Context, accountID string, in VerifyRealnameInput) (RealnameStatus, error) {
	event := audit.Event{
		Action:  audit.Define("compliance.realname.verify"),
		Actor:   audit.UUID(accountID),
		Object:  audit.Ref("realname_verification", accountID),
		Outcome: audit.Unconfirmed,
	}
	defer func() {
		_ = audit.Emit(ctx, s.Audit, event) // Audit emission is best-effort and must not alter committed verification outcomes.
	}()

	if s.Store == nil {
		event.Outcome = audit.Failed
		return RealnameStatus{}, api.ErrStoreUnavailable
	}

	release, ok, retryAfter := admission.BeginWithRetry(ctx, s.Admission, admission.Credentials, admission.VerifiedUUID(accountID))
	if !ok {
		event.Outcome = audit.Denied
		return RealnameStatus{}, RateLimitError{RetryAfterSeconds: retryAfter}
	}
	defer release()

	fullName, docType, docNum, valid := sanitizeRealnameInput(in)
	if !valid {
		event.Outcome = audit.Denied
		return RealnameStatus{}, api.ErrInvalidInput
	}

	if _, exists, err := s.Store.FindRealnameByAccount(ctx, accountID); err != nil {
		event.Outcome = audit.Failed
		return RealnameStatus{}, err
	} else if exists {
		event.Outcome = audit.Denied
		return RealnameStatus{}, api.ErrAlreadyVerified
	}

	docHash := HashDocument(docType, docNum, s.Settings.HashPepper)
	if used, err := s.Store.ExistsDocumentHash(ctx, docHash); err != nil {
		event.Outcome = audit.Failed
		return RealnameStatus{}, err
	} else if used {
		event.Outcome = audit.Denied
		return RealnameStatus{}, api.ErrDocumentAlreadyUsed
	}

	if s.Realname == nil {
		event.Outcome = audit.Failed
		return RealnameStatus{}, realname.ErrUnavailable
	}

	res, err := s.Realname.Verify(ctx, realname.Request{
		FullName:       fullName,
		DocumentType:   docType,
		DocumentNumber: docNum,
	})
	if err != nil {
		if errors.Is(err, realname.ErrInvalidDocument) || errors.Is(err, realname.ErrRejected) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.Failed
		}
		return RealnameStatus{}, err
	}
	if !res.Verified {
		event.Outcome = audit.Denied
		return RealnameStatus{}, realname.ErrRejected
	}

	nowMs := clock.Now(s.Clock).UnixMilli()
	rec := api.RealnameVerification{
		AccountID:      accountID,
		DocumentHash:   docHash,
		MaskedName:     res.MaskedName,
		MaskedDocument: res.MaskedDocument,
		DocumentType:   docType,
		BirthYearMonth: res.BirthYearMonth,
		IsAdult:        res.Adult,
		ProviderRef:    res.ProviderRef,
		VerifiedAt:     nowMs,
	}
	if err := s.Store.SaveRealnameVerification(ctx, rec); err != nil {
		if errors.Is(err, api.ErrAlreadyVerified) || errors.Is(err, api.ErrDocumentAlreadyUsed) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.WriteFailure(err)
		}
		return RealnameStatus{}, err
	}

	event.Outcome = audit.Succeeded
	return RealnameStatus{
		Verified:       true,
		Adult:          rec.IsAdult,
		BirthYearMonth: rec.BirthYearMonth,
		MaskedName:     rec.MaskedName,
		MaskedDocument: rec.MaskedDocument,
		VerifiedAt:     rec.VerifiedAt,
	}, nil
}

// GetYouthMode returns an account's Youth Mode configuration, remaining daily quota, and active lock status.
func (s Service) GetYouthMode(ctx context.Context, accountID string) (YouthModeStatus, error) {
	if s.Store == nil {
		return YouthModeStatus{}, api.ErrStoreUnavailable
	}
	rec, found, err := s.Store.FindYouthMode(ctx, accountID)
	if err != nil {
		return YouthModeStatus{}, err
	}
	if !found {
		return s.buildYouthStatus(defaultYouthRecord(accountID)), nil
	}
	return s.buildYouthStatus(rec), nil
}

// UpdateYouthMode enables, modifies, or disables Youth Mode using Argon2id guardian PIN verification.
func (s Service) UpdateYouthMode(ctx context.Context, accountID string, in UpdateYouthModeInput) (YouthModeStatus, error) {
	event := audit.Event{
		Action:  audit.Define("compliance.youth_mode.update"),
		Actor:   audit.UUID(accountID),
		Object:  audit.Ref("youth_mode", accountID),
		Outcome: audit.Unconfirmed,
	}
	defer func() {
		_ = audit.Emit(ctx, s.Audit, event) // Audit emission is best-effort and must not alter committed youth-mode state.
	}()

	if s.Store == nil {
		event.Outcome = audit.Failed
		return YouthModeStatus{}, api.ErrStoreUnavailable
	}

	release, ok, retryAfter := admission.BeginWithRetry(ctx, s.Admission, admission.Credentials, admission.VerifiedUUID(accountID))
	if !ok {
		event.Outcome = audit.Denied
		return YouthModeStatus{}, RateLimitError{RetryAfterSeconds: retryAfter}
	}
	defer release()

	if in.CurfewStartHour != nil && (*in.CurfewStartHour < 0 || *in.CurfewStartHour > 23) {
		event.Outcome = audit.Denied
		return YouthModeStatus{}, api.ErrInvalidInput
	}
	if in.CurfewEndHour != nil && (*in.CurfewEndHour < 0 || *in.CurfewEndHour > 23) {
		event.Outcome = audit.Denied
		return YouthModeStatus{}, api.ErrInvalidInput
	}
	if in.DailyLimitMinutes != nil && (*in.DailyLimitMinutes < MinDailyLimitMinutes || *in.DailyLimitMinutes > MaxDailyLimitMinutes) {
		event.Outcome = audit.Denied
		return YouthModeStatus{}, api.ErrInvalidInput
	}
	var validatedTZ string
	if strings.TrimSpace(in.Timezone) != "" {
		tz, validTZ := ValidateTimezone(in.Timezone)
		if !validTZ {
			event.Outcome = audit.Denied
			return YouthModeStatus{}, api.ErrInvalidInput
		}
		validatedTZ = tz
	}

	existing, found, err := s.Store.FindYouthMode(ctx, accountID)
	if err != nil {
		event.Outcome = audit.Failed
		return YouthModeStatus{}, err
	}

	rec := defaultYouthRecord(accountID)
	if found {
		rec = existing
	}

	if rec.Enabled {
		if !VerifyPin(rec.PinHash, in.Pin) {
			event.Outcome = audit.Denied
			return YouthModeStatus{}, api.ErrInvalidPin
		}
		if !in.Enabled {
			rec.Enabled = false
			rec.PinHash = ""
			rec.ExtendedUntil = nil
		} else {
			if strings.TrimSpace(in.NewPin) != "" {
				if !ValidPin(in.NewPin) {
					event.Outcome = audit.Denied
					return YouthModeStatus{}, api.ErrInvalidInput
				}
				hashed, hashErr := HashPin(in.NewPin)
				if hashErr != nil {
					event.Outcome = audit.Failed
					return YouthModeStatus{}, hashErr
				}
				rec.PinHash = hashed
			}
		}
	} else if in.Enabled {
		if !ValidPin(in.Pin) {
			event.Outcome = audit.Denied
			return YouthModeStatus{}, api.ErrInvalidInput
		}
		hashed, hashErr := HashPin(in.Pin)
		if hashErr != nil {
			event.Outcome = audit.Failed
			return YouthModeStatus{}, hashErr
		}
		rec.Enabled = true
		rec.PinHash = hashed
		rec.ExtendedUntil = nil
	}

	if in.CurfewStartHour != nil {
		rec.CurfewStartHour = *in.CurfewStartHour
	}
	if in.CurfewEndHour != nil {
		rec.CurfewEndHour = *in.CurfewEndHour
	}
	if in.DailyLimitMinutes != nil {
		rec.DailyLimitMinutes = *in.DailyLimitMinutes
	}
	if validatedTZ != "" {
		rec.Timezone = validatedTZ
	}
	if rec.Timezone == "" {
		rec.Timezone = api.DefaultTimezone
	}
	rec.UpdatedAt = clock.Now(s.Clock).UnixMilli()

	if err := s.Store.UpsertYouthMode(ctx, rec); err != nil {
		event.Outcome = audit.WriteFailure(err)
		return YouthModeStatus{}, err
	}

	event.Outcome = audit.Succeeded
	return s.buildYouthStatus(rec), nil
}

// RecordHeartbeat increments today's Youth Mode usage seconds in the user's timezone and returns remaining quota & lock status.
func (s Service) RecordHeartbeat(ctx context.Context, accountID string, deltaSeconds int) (YouthModeStatus, error) {
	if s.Store == nil {
		return YouthModeStatus{}, api.ErrStoreUnavailable
	}
	if deltaSeconds < MinHeartbeatDeltaSeconds || deltaSeconds > MaxHeartbeatDeltaSeconds {
		return YouthModeStatus{}, api.ErrInvalidInput
	}
	existing, found, err := s.Store.FindYouthMode(ctx, accountID)
	if err != nil {
		return YouthModeStatus{}, err
	}
	if !found || !existing.Enabled {
		if !found {
			return s.buildYouthStatus(defaultYouthRecord(accountID)), nil
		}
		return s.buildYouthStatus(existing), nil
	}

	now := clock.Now(s.Clock)
	loc := ResolveLocation(existing.Timezone)
	today := now.In(loc).Format("2006-01-02")

	updated, ok, err := s.Store.RecordYouthUsage(ctx, accountID, today, deltaSeconds, now.UnixMilli())
	if err != nil {
		return YouthModeStatus{}, err
	}
	if !ok {
		return s.buildYouthStatus(defaultYouthRecord(accountID)), nil
	}
	return s.buildYouthStatus(updated), nil
}

// ExtendYouthMode verifies the guardian PIN and temporarily extends Youth Mode access by 1..120 minutes.
func (s Service) ExtendYouthMode(ctx context.Context, accountID, pin string, extendMinutes int) (YouthModeStatus, error) {
	event := audit.Event{
		Action:  audit.Define("compliance.youth_mode.extend"),
		Actor:   audit.UUID(accountID),
		Object:  audit.Ref("youth_mode", accountID),
		Outcome: audit.Unconfirmed,
	}
	defer func() {
		_ = audit.Emit(ctx, s.Audit, event) // Audit emission is best-effort and must not alter committed extension outcomes.
	}()

	if s.Store == nil {
		event.Outcome = audit.Failed
		return YouthModeStatus{}, api.ErrStoreUnavailable
	}
	if extendMinutes < MinExtendMinutes || extendMinutes > MaxExtendMinutes {
		event.Outcome = audit.Denied
		return YouthModeStatus{}, api.ErrInvalidInput
	}

	release, ok, retryAfter := admission.BeginWithRetry(ctx, s.Admission, admission.Credentials, admission.VerifiedUUID(accountID))
	if !ok {
		event.Outcome = audit.Denied
		return YouthModeStatus{}, RateLimitError{RetryAfterSeconds: retryAfter}
	}
	defer release()

	existing, found, err := s.Store.FindYouthMode(ctx, accountID)
	if err != nil {
		event.Outcome = audit.Failed
		return YouthModeStatus{}, err
	}
	if !found || !existing.Enabled {
		event.Outcome = audit.Denied
		return YouthModeStatus{}, api.ErrYouthModeNotEnabled
	}
	if !VerifyPin(existing.PinHash, pin) {
		event.Outcome = audit.Denied
		return YouthModeStatus{}, api.ErrInvalidPin
	}

	now := clock.Now(s.Clock)
	extendedUntil := now.Add(time.Duration(extendMinutes) * time.Minute).UnixMilli()
	updated, updatedOK, err := s.Store.SetYouthExtension(ctx, accountID, extendedUntil, now.UnixMilli())
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		return YouthModeStatus{}, err
	}
	if !updatedOK {
		event.Outcome = audit.Denied
		return YouthModeStatus{}, api.ErrYouthModeNotEnabled
	}

	event.Outcome = audit.Succeeded
	return s.buildYouthStatus(updated), nil
}

// AdminUnbindRealname removes a user's real-name verification record on behalf of an elevated administrator.
func (s Service) AdminUnbindRealname(ctx context.Context, actorAccountID, targetAccountID string) (bool, error) {
	event := audit.Event{
		Action:  audit.Define("compliance.admin.realname.unbind"),
		Actor:   audit.UUID(actorAccountID),
		Object:  audit.Ref("realname_verification", targetAccountID),
		Outcome: audit.Unconfirmed,
	}
	defer func() {
		_ = audit.Emit(ctx, s.Audit, event)
	}()
	if s.Store == nil {
		event.Outcome = audit.Failed
		return false, api.ErrStoreUnavailable
	}
	deleted, err := s.Store.DeleteRealname(ctx, targetAccountID)
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		return false, err
	}
	if !deleted {
		event.Outcome = audit.Unchanged
		return false, nil
	}
	event.Outcome = audit.Succeeded
	return true, nil
}

// AdminResetYouthModePin disables Youth Mode and clears a forgotten guardian PIN on behalf of an administrator.
func (s Service) AdminResetYouthModePin(ctx context.Context, actorAccountID, targetAccountID string) (YouthModeStatus, error) {
	event := audit.Event{
		Action:  audit.Define("compliance.admin.youth_mode.reset_pin"),
		Actor:   audit.UUID(actorAccountID),
		Object:  audit.Ref("youth_mode", targetAccountID),
		Outcome: audit.Unconfirmed,
	}
	defer func() {
		_ = audit.Emit(ctx, s.Audit, event)
	}()
	if s.Store == nil {
		event.Outcome = audit.Failed
		return YouthModeStatus{}, api.ErrStoreUnavailable
	}
	rec, err := s.Store.ResetYouthModePin(ctx, targetAccountID, clock.Now(s.Clock).UnixMilli())
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		return YouthModeStatus{}, err
	}
	event.Outcome = audit.Succeeded
	return s.buildYouthStatus(rec), nil
}

// ExportAccountData serializes non-sensitive masked real-name status and Youth Mode settings for personal data export.
func ExportAccountData(ctx context.Context, st api.Store, accountID string) ([]byte, error) {
	if st == nil {
		return nil, api.ErrStoreUnavailable
	}
	ver, hasVer, err := st.FindRealnameByAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}
	ym, hasYM, err := st.FindYouthMode(ctx, accountID)
	if err != nil {
		return nil, err
	}

	type exportedRealname struct {
		Verified       bool   `json:"verified"`
		Adult          bool   `json:"adult"`
		DocumentType   string `json:"documentType,omitempty"`
		BirthYearMonth string `json:"birthYearMonth,omitempty"`
		MaskedName     string `json:"maskedName,omitempty"`
		MaskedDocument string `json:"maskedDocument,omitempty"`
		VerifiedAt     string `json:"verifiedAt,omitempty"`
	}
	type exportedYouthMode struct {
		Enabled           bool   `json:"enabled"`
		CurfewStartHour   int    `json:"curfewStartHour"`
		CurfewEndHour     int    `json:"curfewEndHour"`
		DailyLimitMinutes int    `json:"dailyLimitMinutes"`
		UsedSecondsToday  int    `json:"usedSecondsToday"`
		UsageDay          string `json:"usageDay,omitempty"`
		Timezone          string `json:"timezone"`
		ExtendedUntil     string `json:"extendedUntil,omitempty"`
		UpdatedAt         string `json:"updatedAt,omitempty"`
	}
	payload := struct {
		RealnameVerification exportedRealname   `json:"realnameVerification"`
		YouthMode            *exportedYouthMode `json:"youthMode,omitempty"`
	}{
		RealnameVerification: exportedRealname{Verified: false, Adult: false},
	}
	if hasVer {
		payload.RealnameVerification = exportedRealname{
			Verified:       true,
			Adult:          ver.IsAdult,
			DocumentType:   ver.DocumentType,
			BirthYearMonth: ver.BirthYearMonth,
			MaskedName:     ver.MaskedName,
			MaskedDocument: ver.MaskedDocument,
			VerifiedAt:     time.UnixMilli(ver.VerifiedAt).UTC().Format(time.RFC3339),
		}
	}
	if hasYM {
		outYM := &exportedYouthMode{
			Enabled:           ym.Enabled,
			CurfewStartHour:   ym.CurfewStartHour,
			CurfewEndHour:     ym.CurfewEndHour,
			DailyLimitMinutes: ym.DailyLimitMinutes,
			UsedSecondsToday:  ym.UsedSecondsToday,
			UsageDay:          ym.UsageDay,
			Timezone:          ym.Timezone,
		}
		if ym.ExtendedUntil != nil && *ym.ExtendedUntil > 0 {
			outYM.ExtendedUntil = time.UnixMilli(*ym.ExtendedUntil).UTC().Format(time.RFC3339)
		}
		if ym.UpdatedAt > 0 {
			outYM.UpdatedAt = time.UnixMilli(ym.UpdatedAt).UTC().Format(time.RFC3339)
		}
		payload.YouthMode = outYM
	}
	return json.MarshalIndent(payload, "", "  ")
}

// HashDocument derives a keyed HMAC-SHA256 (or SHA-256 when pepper is unset) digest of normalized documentType + documentNumber.
func HashDocument(documentType, documentNumber, pepper string) string {
	canonical := strings.ToLower(strings.TrimSpace(documentType)) + ":" + strings.ToUpper(strings.TrimSpace(documentNumber))
	if pepper != "" {
		mac := hmac.New(sha256.New, []byte(pepper))
		_, _ = mac.Write([]byte(canonical)) // hash.Hash.Write never returns an error per Go stdlib contract.
		return hex.EncodeToString(mac.Sum(nil))
	}
	sum := sha256.Sum256([]byte(canonical))
	return hex.EncodeToString(sum[:])
}

func (s Service) buildYouthStatus(rec api.YouthModeRecord) YouthModeStatus {
	now := clock.Now(s.Clock)
	tz := rec.Timezone
	if tz == "" {
		tz = api.DefaultTimezone
	}
	loc := ResolveLocation(tz)
	localNow := now.In(loc)
	today := localNow.Format("2006-01-02")

	used := 0
	if rec.UsageDay == today {
		used = rec.UsedSecondsToday
	}
	limitSeconds := rec.DailyLimitMinutes * 60
	remaining := limitSeconds - used
	if remaining < 0 {
		remaining = 0
	}

	var ext *int64
	isExtended := false
	if rec.ExtendedUntil != nil && *rec.ExtendedUntil > now.UnixMilli() {
		v := *rec.ExtendedUntil
		ext = &v
		isExtended = true
	}

	locked := false
	lockReason := ""
	if rec.Enabled && !isExtended {
		if InCurfew(localNow.Hour(), rec.CurfewStartHour, rec.CurfewEndHour) {
			locked = true
			lockReason = "youth_curfew"
		} else if limitSeconds > 0 && used >= limitSeconds {
			locked = true
			lockReason = "youth_quota_exceeded"
		}
	}

	return YouthModeStatus{
		Enabled:           rec.Enabled,
		CurfewStartHour:   rec.CurfewStartHour,
		CurfewEndHour:     rec.CurfewEndHour,
		DailyLimitMinutes: rec.DailyLimitMinutes,
		UsedSecondsToday:  used,
		RemainingSeconds:  remaining,
		Timezone:          tz,
		ExtendedUntil:     ext,
		Locked:            locked,
		LockReason:        lockReason,
	}
}

func defaultYouthRecord(accountID string) api.YouthModeRecord {
	return api.YouthModeRecord{
		AccountID:         accountID,
		Enabled:           false,
		CurfewStartHour:   api.DefaultCurfewStartHour,
		CurfewEndHour:     api.DefaultCurfewEndHour,
		DailyLimitMinutes: api.DefaultDailyLimitMinutes,
		Timezone:          api.DefaultTimezone,
	}
}

func sanitizeRealnameInput(in VerifyRealnameInput) (name, docType, docNum string, ok bool) {
	name = strings.TrimSpace(in.FullName)
	docType = strings.ToLower(strings.TrimSpace(in.DocumentType))
	docNum = strings.ToUpper(strings.TrimSpace(in.DocumentNumber))

	runes := []rune(name)
	if len(runes) < 2 || len(runes) > 64 || docType == "" || len(docType) > 32 || docNum == "" || len(docNum) > 64 {
		return "", "", "", false
	}
	for _, r := range runes {
		if unicode.IsControl(r) {
			return "", "", "", false
		}
	}
	for _, r := range docNum {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return "", "", "", false
		}
	}
	return name, docType, docNum, true
}
