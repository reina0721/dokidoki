// Package api defines the public domain contracts for domains.playgrounds
// (global-sequence achievement certificates, verifiable comment floor raffles,
// scheduled festival themes, atomic passphrase airdrops, and time capsules).
package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const (
	CriteriaOpen           = "open"
	CriteriaManual         = "manual"
	CriteriaAccountAgeDays = "account_age_days"
	CriteriaUIDRange       = "uid_range"
	CriteriaClaimCode      = "claim_code"

	DrawModeTailNumber       = "tail_number"
	DrawModeVerifiableRandom = "verifiable_random"

	RaffleStatusOpen     = "open"
	RaffleStatusDrawn    = "drawn"
	RaffleStatusCanceled = "canceled"

	TargetVideo   = "video"
	TargetMoment  = "moment"
	TargetArticle = "article"
	TargetTopic   = "topic"

	CapsulePrivate = "private"
	CapsulePublic  = "public"
)

var (
	ErrNotFound          = errors.New("playgrounds resource not found")
	ErrConflict          = errors.New("playgrounds resource conflict")
	ErrInvalidInput      = errors.New("playgrounds invalid input")
	ErrForbidden         = errors.New("playgrounds operation forbidden")
	ErrAlreadyUnlocked   = errors.New("achievement already unlocked")
	ErrCriteriaNotMet    = errors.New("achievement unlock criteria not met")
	ErrSupplyExhausted   = errors.New("achievement limited supply exhausted")
	ErrDisabled          = errors.New("achievement is disabled")
	ErrAlreadyDrawn      = errors.New("raffle has already been drawn")
	ErrNoEligibleEntries = errors.New("raffle has no eligible floor entries")
	ErrDrawNotReady      = errors.New("raffle draw time has not been reached")
	ErrAirdropNotFound   = errors.New("passphrase airdrop not found")
	ErrAirdropInactive   = errors.New("passphrase airdrop is not active")
	ErrAlreadyClaimed    = errors.New("passphrase airdrop already claimed")
	ErrQuotaExhausted    = errors.New("passphrase airdrop quota exhausted")
)

// FormatCertNumber formats a positive global certificate sequence number as #0001.
func FormatCertNumber(n int64) string {
	if n < 1 {
		return "#0000"
	}
	return fmt.Sprintf("#%04d", n)
}

// FormatCertCode formats an optional semantic prefix + global certificate number.
func FormatCertCode(prefix string, n int64) string {
	label := FormatCertNumber(n)
	p := strings.TrimSpace(prefix)
	if p == "" {
		return label
	}
	return p + "-" + label
}

// NormalizePassphrase canonicalizes a passphrase by trimming and collapsing whitespace to lowercase.
func NormalizePassphrase(raw string) string {
	fields := strings.Fields(strings.TrimSpace(raw))
	return strings.ToLower(strings.Join(fields, " "))
}

// HashPassphrase computes the SHA-256 hex digest of a normalized passphrase or claim code.
func HashPassphrase(raw string) string {
	norm := NormalizePassphrase(raw)
	if norm == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(norm))
	return hex.EncodeToString(sum[:])
}

// AchievementDefinition defines one badge/achievement template in the catalog.
type AchievementDefinition struct {
	AchievementID     string
	Title             string
	Description       string
	ClueText          string
	IconKey           string
	Category          string
	CertPrefix        string
	CriteriaType      string
	MinAccountAgeDays int
	MaxUID            int64
	ClaimCodeHash     string
	MaxSupply         int64
	UnlockCount       int64
	Hidden            bool
	Enabled           bool
	SortOrder         int
	CreatedBy         string
	CreatedAt         int64
	UpdatedAt         int64
}

type CreateAchievementInput struct {
	AchievementID     string
	Title             string
	Description       string
	ClueText          string
	IconKey           string
	Category          string
	CertPrefix        string
	CriteriaType      string
	MinAccountAgeDays int
	MaxUID            int64
	ClaimCode         string
	MaxSupply         int64
	Hidden            bool
	Enabled           bool
	SortOrder         int
	ActorAccountID    string
	Now               int64
}

type PatchAchievementInput struct {
	Title             *string
	Description       *string
	ClueText          *string
	IconKey           *string
	Category          *string
	CertPrefix        *string
	CriteriaType      *string
	MinAccountAgeDays *int
	MaxUID            *int64
	ClaimCode         *string
	MaxSupply         *int64
	Hidden            *bool
	Enabled           *bool
	SortOrder         *int
	Now               int64
}

// AchievementUnlock represents a user's unlocked achievement with global monotonic certNumber.
type AchievementUnlock struct {
	UnlockID      string
	AchievementID string
	AccountID     string
	UID           int64
	CertNumber    int64
	CertLabel     string
	CertCode      string
	GrantedBy     string
	Reason        string
	UnlockedAt    int64
}

// FloorRaffle describes a comment floor raffle ("踩楼抽奖") bound to a content work.
type FloorRaffle struct {
	RaffleID          string
	CreatorAccountID  string
	CreatorUID        int64
	TargetType        string
	TargetRef         string
	Title             string
	Description       string
	DrawMode          string
	TailNumbers       []int
	WinnerCount       int
	DrawAt            int64
	MinAccountAgeDays int
	MinLevel          int
	DedupeByAccount   bool
	PublicSeed        string
	Status            string
	CreatedAt         int64
	UpdatedAt         int64
	DrawnAt           *int64
}

type CreateRaffleInput struct {
	CreatorAccountID  string
	CreatorUID        int64
	TargetType        string
	TargetRef         string
	Title             string
	Description       string
	DrawMode          string
	TailNumbers       []int
	WinnerCount       int
	DrawAt            int64
	MinAccountAgeDays int
	MinLevel          int
	DedupeByAccount   bool
	PublicSeed        string
	Now               int64
}

// FloorCandidate represents one comment floor entry evaluated during a raffle draw.
type FloorCandidate struct {
	Floor            int64
	CommentID        string
	AccountID        string
	UID              int64
	AccountCreatedAt int64
	UserLevel        int
	Deleted          bool
}

// RaffleWinner records one deterministically selected floor winner and its SHA-256 proof.
type RaffleWinner struct {
	Rank      int
	Floor     int64
	CommentID string
	AccountID string
	UID       int64
	ProofHash string
}

// FloorRaffleOutcome is the immutable published draw outcome persisted in floor-raffle-results.
type FloorRaffleOutcome struct {
	RaffleID              string
	DrawMode              string
	PublicSeed            string
	EffectiveSeed         string
	VerificationAlgorithm string
	ResultDigest          string
	TotalCandidates       int
	EligibleCandidates    int
	FilteredAltCount      int
	Winners               []RaffleWinner
	DrawnByAccountID      string
	DrawnAt               int64
}

// FestivalTheme configures scheduled site-wide visual atmosphere with kill-switch & preview gating.
type FestivalTheme struct {
	ThemeID          string
	Name             string
	Description      string
	LogoURL          string
	ParticlePreset   string
	ProgressIconURL  string
	SkinKey          string
	AccentColor      string
	BannerText       string
	Priority         int
	StartAt          int64
	EndAt            int64
	Enabled          bool
	KillSwitch       bool
	PreviewOnly      bool
	PreviewAllowUIDs []int64
	Version          int64
	UpdatedBy        string
	CreatedAt        int64
	UpdatedAt        int64
}

type CreateFestivalThemeInput struct {
	ThemeID          string
	Name             string
	Description      string
	LogoURL          string
	ParticlePreset   string
	ProgressIconURL  string
	SkinKey          string
	AccentColor      string
	BannerText       string
	Priority         int
	StartAt          int64
	EndAt            int64
	Enabled          bool
	KillSwitch       bool
	PreviewOnly      bool
	PreviewAllowUIDs []int64
	ActorAccountID   string
	Now              int64
}

type PatchFestivalThemeInput struct {
	Name             *string
	Description      *string
	LogoURL          *string
	ParticlePreset   *string
	ProgressIconURL  *string
	SkinKey          *string
	AccentColor      *string
	BannerText       *string
	Priority         *int
	StartAt          *int64
	EndAt            *int64
	Enabled          *bool
	KillSwitch       *bool
	PreviewOnly      *bool
	PreviewAllowUIDs *[]int64
	ActorAccountID   string
	Now              int64
}

// PassphraseAirdrop describes a limited-quota passphrase drop.
type PassphraseAirdrop struct {
	AirdropID         string
	Title             string
	Description       string
	PassphraseHash    string
	PassphraseHint    string
	RewardType        string
	RewardRef         string
	TotalQuota        int64
	RemainingQuota    int64
	MinAccountAgeDays int
	Enabled           bool
	StartAt           int64
	EndAt             int64
	CreatedBy         string
	CreatedAt         int64
	UpdatedAt         int64
}

type CreateAirdropInput struct {
	AirdropID         string
	Title             string
	Description       string
	Passphrase        string
	PassphraseHint    string
	RewardType        string
	RewardRef         string
	TotalQuota        int64
	MinAccountAgeDays int
	Enabled           bool
	StartAt           int64
	EndAt             int64
	ActorAccountID    string
	Now               int64
}

type PatchAirdropInput struct {
	Title             *string
	Description       *string
	Passphrase        *string
	PassphraseHint    *string
	RewardType        *string
	RewardRef         *string
	RemainingQuota    *int64
	MinAccountAgeDays *int
	Enabled           *bool
	StartAt           *int64
	EndAt             *int64
	Now               int64
}

// AirdropClaim records one atomic user claim against a PassphraseAirdrop.
type AirdropClaim struct {
	ClaimID    string
	AirdropID  string
	AccountID  string
	UID        int64
	RewardType string
	RewardRef  string
	ClaimedAt  int64
}

// TimeCapsule stores a sealed message whose payload stays redacted until unlockAt.
type TimeCapsule struct {
	CapsuleID     string
	AccountID     string
	UID           int64
	Title         string
	Visibility    string
	UnlockAt      int64
	SealedPayload string
	SealedSummary string
	CreatedAt     int64
	UpdatedAt     int64
}

type CreateTimeCapsuleInput struct {
	AccountID     string
	UID           int64
	Title         string
	Visibility    string
	UnlockAt      int64
	SealedPayload string
	SealedSummary string
	Now           int64
}

// ExportBundle holds a user's playgrounds data for personal data export.
type ExportBundle struct {
	Unlocks  []AchievementUnlock
	Claims   []AirdropClaim
	Capsules []TimeCapsule
	Raffles  []FloorRaffle
}

// Store defines the persistence contract owned by domains.playgrounds.
type Store interface {
	// Achievements
	ListAchievements(ctx context.Context, includeDisabled bool) ([]AchievementDefinition, error)
	GetAchievement(ctx context.Context, achievementID string) (AchievementDefinition, bool, error)
	CreateAchievement(ctx context.Context, in CreateAchievementInput) (AchievementDefinition, error)
	PatchAchievement(ctx context.Context, achievementID string, in PatchAchievementInput) (AchievementDefinition, error)
	DeleteAchievement(ctx context.Context, achievementID string) error
	ListUserAchievements(ctx context.Context, accountID string) ([]AchievementUnlock, error)
	ListUserAchievementsByUID(ctx context.Context, uid int64) ([]AchievementUnlock, error)
	UnlockAchievement(ctx context.Context, achievementID, accountID string, uid int64, grantedBy, reason string, now int64) (AchievementUnlock, error)

	// Comment Floor Raffles
	CreateRaffle(ctx context.Context, in CreateRaffleInput) (FloorRaffle, error)
	GetRaffle(ctx context.Context, raffleID string) (FloorRaffle, *FloorRaffleOutcome, bool, error)
	ListRaffles(ctx context.Context, status string, page, pageSize int) ([]FloorRaffle, map[string]FloorRaffleOutcome, int64, error)
	SaveRaffleOutcome(ctx context.Context, outcome FloorRaffleOutcome) (FloorRaffleOutcome, error)

	// Festival Themes
	ListFestivalThemes(ctx context.Context) ([]FestivalTheme, error)
	GetFestivalTheme(ctx context.Context, themeID string) (FestivalTheme, bool, error)
	CreateFestivalTheme(ctx context.Context, in CreateFestivalThemeInput) (FestivalTheme, error)
	PatchFestivalTheme(ctx context.Context, themeID string, in PatchFestivalThemeInput) (FestivalTheme, error)
	DeleteFestivalTheme(ctx context.Context, themeID string) error
	FindActiveFestivalThemes(ctx context.Context, now int64) ([]FestivalTheme, error)

	// Passphrase Airdrops
	ListAirdrops(ctx context.Context) ([]PassphraseAirdrop, error)
	GetAirdrop(ctx context.Context, airdropID string) (PassphraseAirdrop, bool, error)
	GetAirdropByPassphraseHash(ctx context.Context, passphraseHash string) (PassphraseAirdrop, bool, error)
	CreateAirdrop(ctx context.Context, in CreateAirdropInput) (PassphraseAirdrop, error)
	PatchAirdrop(ctx context.Context, airdropID string, in PatchAirdropInput) (PassphraseAirdrop, error)
	DeleteAirdrop(ctx context.Context, airdropID string) error
	ClaimAirdropAtomic(ctx context.Context, airdrop PassphraseAirdrop, accountID string, uid int64, now int64) (AirdropClaim, int64, error)

	// Time Capsules
	CreateTimeCapsule(ctx context.Context, in CreateTimeCapsuleInput) (TimeCapsule, error)
	ListMyTimeCapsules(ctx context.Context, accountID string) ([]TimeCapsule, error)
	ListAdminTimeCapsules(ctx context.Context, visibility, query string, page, pageSize int) ([]TimeCapsule, int64, error)
	GetTimeCapsule(ctx context.Context, capsuleID string) (TimeCapsule, bool, error)
	AdminDeleteTimeCapsule(ctx context.Context, capsuleID string) error

	// Lifecycle / data portability
	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}

func ValidCriteriaType(t string) bool {
	switch t {
	case CriteriaOpen, CriteriaManual, CriteriaAccountAgeDays, CriteriaUIDRange, CriteriaClaimCode:
		return true
	default:
		return false
	}
}

func ValidDrawMode(m string) bool {
	return m == DrawModeTailNumber || m == DrawModeVerifiableRandom
}

func ValidTargetType(t string) bool {
	switch t {
	case TargetVideo, TargetMoment, TargetArticle, TargetTopic:
		return true
	default:
		return false
	}
}

func ValidCapsuleVisibility(v string) bool {
	return v == CapsulePrivate || v == CapsulePublic
}
