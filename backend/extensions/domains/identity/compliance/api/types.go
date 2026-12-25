package api

import (
	"context"
	"errors"
)

const (
	DefaultCurfewStartHour   = 22
	DefaultCurfewEndHour     = 6
	DefaultDailyLimitMinutes = 40
	DefaultTimezone          = "Asia/Shanghai"
)

var (
	ErrAlreadyVerified     = errors.New("account already real-name verified")
	ErrDocumentAlreadyUsed = errors.New("identity document already verified on another account")
	ErrInvalidPin          = errors.New("invalid youth mode guardian pin")
	ErrYouthModeNotEnabled = errors.New("youth mode is not enabled")
	ErrInvalidInput        = errors.New("invalid compliance input")
	ErrStoreUnavailable    = errors.New("compliance store unavailable")
)

// RealnameVerification stores masked KYC results and a keyed digest without retaining raw ID numbers.
type RealnameVerification struct {
	AccountID      string
	DocumentHash   string
	MaskedName     string
	MaskedDocument string
	DocumentType   string
	BirthYearMonth string
	IsAdult        bool
	ProviderRef    string
	VerifiedAt     int64
}

// YouthModeRecord stores server-side Youth Mode curfew, quota, and Argon2id PIN hash state.
type YouthModeRecord struct {
	AccountID         string
	Enabled           bool
	PinHash           string
	CurfewStartHour   int
	CurfewEndHour     int
	DailyLimitMinutes int
	UsedSecondsToday  int
	UsageDay          string
	ExtendedUntil     *int64
	Timezone          string
	UpdatedAt         int64
}

// PolicySnapshot combines an account's verification and youth-mode state for access evaluation.
type PolicySnapshot struct {
	Verification *RealnameVerification
	YouthMode    *YouthModeRecord
}

// Status provides a narrow read-only query port for other domains checking Youth Mode state.
type Status interface {
	IsYouthModeActive(ctx context.Context, accountID string) (bool, error)
}

// Store defines the persistence contract owned by domains.compliance.
type Store interface {
	Status
	GetPolicySnapshot(ctx context.Context, accountID string) (PolicySnapshot, error)
	FindRealnameByAccount(ctx context.Context, accountID string) (RealnameVerification, bool, error)
	ExistsDocumentHash(ctx context.Context, documentHash string) (bool, error)
	SaveRealnameVerification(ctx context.Context, rec RealnameVerification) error
	FindYouthMode(ctx context.Context, accountID string) (YouthModeRecord, bool, error)
	UpsertYouthMode(ctx context.Context, rec YouthModeRecord) error
	RecordYouthUsage(ctx context.Context, accountID, usageDay string, deltaSeconds int, updatedAt int64) (YouthModeRecord, bool, error)
	SetYouthExtension(ctx context.Context, accountID string, extendedUntil, updatedAt int64) (YouthModeRecord, bool, error)
	DeleteRealname(ctx context.Context, accountID string) (bool, error)
	ResetYouthModePin(ctx context.Context, accountID string, updatedAt int64) (YouthModeRecord, error)
	DeleteAccountCompliance(ctx context.Context, accountID string) error
}
