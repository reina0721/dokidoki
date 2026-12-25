// Package api defines the public domain contracts for domains.vanity
// (vanity UID vault, hot-reloadable skip rules, claim vouchers, and /@handle short-links).
package api

import (
	"context"
	"errors"
)

const (
	KindUID     = "uid"
	KindVideoID = "video_id"

	VaultStatusReserved  = "reserved"
	VaultStatusAvailable = "available"
	VaultStatusClaimed   = "claimed"

	TierLegendary = "legendary"
	TierEpic      = "epic"
	TierRare      = "rare"
	TierMemorial  = "memorial"
	TierStandard  = "standard"

	PatternRange      = "range"
	PatternRepeating  = "repeating"
	PatternSequential = "sequential"
	PatternPalindrome = "palindrome"
	PatternSuffix     = "suffix"
	PatternMemorial   = "memorial"

	VoucherStatusActive   = "active"
	VoucherStatusReserved = "reserved"
	VoucherStatusRedeemed = "redeemed"
	VoucherStatusRevoked  = "revoked"

	DefaultReservationTTLMillis int64 = 5 * 60 * 1000
)

var (
	ErrNotFound               = errors.New("vanity resource not found")
	ErrConflict               = errors.New("vanity resource conflict")
	ErrInvalidInput           = errors.New("vanity invalid input")
	ErrForbidden              = errors.New("vanity operation forbidden")
	ErrReservedHandle         = errors.New("vanity handle is reserved")
	ErrHandleTaken            = errors.New("vanity handle is already taken")
	ErrHandleCooldown         = errors.New("vanity handle change is in cooldown")
	ErrVoucherNotFound        = errors.New("vanity voucher not found")
	ErrVoucherExpired         = errors.New("vanity voucher expired")
	ErrVoucherAlreadyRedeemed = errors.New("vanity voucher already redeemed")
	ErrVoucherRevoked         = errors.New("vanity voucher revoked")
	ErrVaultUnavailable       = errors.New("vanity vault number is not available")
	ErrUIDAlreadyTaken        = errors.New("vanity target uid is already assigned")
)

// IDPolicy is an unnamed interface alias so accounts.store can bind vanity.id-policy@1
// statically without importing domains/community/vanity/api.
type IDPolicy = interface {
	NextEligible(int64) int64
}

// VaultEntry represents one reserved, available, or claimed vanity number in the vault.
type VaultEntry struct {
	EntryID           string
	Kind              string
	Number            int64
	Status            string
	Tier              string
	AssignedAccountID string
	Note              string
	CreatedBy         string
	CreatedAt         int64
	UpdatedAt         int64
	ClaimedAt         *int64
	ReservedUntil     *int64
}

// CreateVaultEntryInput configures adding a number to the vanity vault.
type CreateVaultEntryInput struct {
	Kind          string
	Number        int64
	Status        string
	Tier          string
	Note          string
	CreatedBy     string
	ReservedUntil *int64
	Now           int64
}

// VaultFilter filters admin vault listings.
type VaultFilter struct {
	Kind     string
	Status   string
	Tier     string
	Page     int
	PageSize int
}

// VoucherFilter filters admin voucher listings.
type VoucherFilter struct {
	Status   string
	Query    string
	Page     int
	PageSize int
}

// SkipRule defines a deterministic allocator skip rule stored in vanity-skip-rules.
type SkipRule struct {
	RuleID      string
	Kind        string
	PatternType string
	Start       int64
	End         int64
	Suffix      string
	MinDigits   int
	Numbers     []int64
	Enabled     bool
	Note        string
	UpdatedBy   string
	UpdatedAt   int64
}

// Voucher represents a targeted or open vanity UID claim voucher.
type Voucher struct {
	VoucherID           string
	VoucherCode         string
	TargetUID           *int64
	AllowedTiers        []string
	OwnerAccountID      string
	Status              string
	RedeemedByAccountID string
	RedeemedUID         *int64
	PreviousUID         *int64
	Note                string
	IssuedBy            string
	ExpiresAt           *int64
	ReservedUntil       *int64
	CreatedAt           int64
	RedeemedAt          *int64
}

// IssueVoucherInput configures issuing a new vanity claim voucher.
type IssueVoucherInput struct {
	VoucherCode    string
	TargetUID      *int64
	AllowedTiers   []string
	OwnerAccountID string
	Note           string
	IssuedBy       string
	ExpiresAt      *int64
	Now            int64
}

// RedeemReservation holds the atomic CAS reservation state prior to SwapUID.
type RedeemReservation struct {
	Voucher          Voucher
	TargetUID        int64
	VaultEntryID     string
	PrevVaultStatus  string
	HadVaultEntry    bool
}

// HandleRecord represents a user's personal /@handle short-link mapping.
type HandleRecord struct {
	AccountID        string
	UID              int64
	Handle           string
	NormalizedHandle string
	CreatedAt        int64
	UpdatedAt        int64
}

// ExportBundle holds a user's vanity data for personal data export.
type ExportBundle struct {
	Handle   *HandleRecord
	Vouchers []Voucher
	Claimed  []VaultEntry
}

// PolicyReloader reloads or updates the lock-free O(1) allocator jump snapshot in memory.
type PolicyReloader interface {
	Reload(ctx context.Context) error
	UpdateRules(ctx context.Context, kind string, rules []SkipRule) error
}

// Store defines the persistence contract owned by domains.vanity.
type Store interface {
	// Handles
	GetHandleByNormalized(ctx context.Context, normalized string) (HandleRecord, bool, error)
	GetHandleByAccountID(ctx context.Context, accountID string) (HandleRecord, bool, error)
	UpsertHandle(ctx context.Context, accountID string, uid int64, handle, normalized string, cooldownMillis, now int64) (record HandleRecord, previousNormalized string, err error)
	DeleteHandle(ctx context.Context, accountID string) (previousNormalized string, deleted bool, err error)
	AdminReleaseHandle(ctx context.Context, normalized string) (HandleRecord, bool, error)
	UpdateHandleUID(ctx context.Context, accountID string, newUID int64, now int64) (normalized string, err error)

	// Vault
	ListVault(ctx context.Context, filter VaultFilter) ([]VaultEntry, int64, error)
	CreateVaultEntry(ctx context.Context, in CreateVaultEntryInput) (VaultEntry, error)
	DeleteVaultEntry(ctx context.Context, entryID string) (VaultEntry, error)

	// Skip rules
	ListSkipRules(ctx context.Context, kind string) ([]SkipRule, error)
	ReplaceSkipRules(ctx context.Context, kind string, rules []SkipRule, actorID string, now int64) ([]SkipRule, error)

	// Vouchers
	ListUserVouchers(ctx context.Context, accountID string) ([]Voucher, error)
	ListAdminVouchers(ctx context.Context, filter VoucherFilter) ([]Voucher, int64, error)
	IssueVoucher(ctx context.Context, in IssueVoucherInput) (Voucher, error)
	RevokeVoucher(ctx context.Context, codeOrID string, now int64) (Voucher, error)
	ReserveVoucherForRedeem(ctx context.Context, voucherCode, accountID string, requestedUID *int64, now int64) (RedeemReservation, error)
	FinalizeVoucherRedeem(ctx context.Context, res RedeemReservation, accountID string, oldUID, newUID, now int64) (Voucher, error)
	RollbackVoucherRedeem(ctx context.Context, res RedeemReservation, now int64) error

	// Lifecycle / data portability
	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}

// ValidKind reports whether kind is a supported vanity number domain.
func ValidKind(kind string) bool {
	return kind == KindUID || kind == KindVideoID
}

// ValidVaultStatus reports whether status is a valid vault entry state.
func ValidVaultStatus(status string) bool {
	switch status {
	case VaultStatusReserved, VaultStatusAvailable, VaultStatusClaimed:
		return true
	default:
		return false
	}
}

// ValidTier reports whether tier is a recognized vanity rarity tier.
func ValidTier(tier string) bool {
	switch tier {
	case TierLegendary, TierEpic, TierRare, TierMemorial, TierStandard:
		return true
	default:
		return false
	}
}

// ValidPatternType reports whether patternType is a supported skip-rule pattern.
func ValidPatternType(patternType string) bool {
	switch patternType {
	case PatternRange, PatternRepeating, PatternSequential, PatternPalindrome, PatternSuffix, PatternMemorial:
		return true
	default:
		return false
	}
}
