// Package api defines the storage-neutral domain contracts for official verification badges.
package api

import (
	"context"
	"errors"
)

const (
	TierCreatorYellow    = "creator_yellow"
	TierOrganizationBlue = "organization_blue"
	TierDomainExpert     = "domain_expert"

	StatusPending  = "pending"
	StatusApproved = "approved"
	StatusRejected = "rejected"
)

var (
	ErrNotFound                 = errors.New("verification record not found")
	ErrPendingApplicationExists = errors.New("pending verification application already exists")
	ErrApplicationNotPending    = errors.New("verification application is not pending")
	ErrInvalidTier              = errors.New("invalid verification tier")
	ErrInvalidInput             = errors.New("invalid verification input")
)

// ValidTier reports whether tier is a supported official verification tier.
func ValidTier(tier string) bool {
	switch tier {
	case TierCreatorYellow, TierOrganizationBlue, TierDomainExpert:
		return true
	default:
		return false
	}
}

// ValidStatus reports whether status is a supported application status filter.
func ValidStatus(status string) bool {
	switch status {
	case StatusPending, StatusApproved, StatusRejected:
		return true
	default:
		return false
	}
}

// OfficialBadge is the narrow cross-leaf projection exposed via badges.summary@1.0.0.
// Declared as an unnamed struct alias so sibling consumers bind statically without
// importing badges/api.
type OfficialBadge = struct {
	Tier     string
	Title    string
	Category string
}

// BadgeReader exposes batched active official verification badge lookups.
type BadgeReader interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]OfficialBadge, error)
}

// Verification describes an account's granted official verification badge.
type Verification struct {
	AccountID string
	UID       int64
	Tier      string
	Title     string
	Category  string
	GrantedBy string
	GrantedAt int64
	ExpiresAt int64
}

// Application describes a user's official verification application ticket.
type Application struct {
	ApplicationID     string
	AccountID         string
	UID               int64
	Tier              string
	Title             string
	Category          string
	EvidenceNote      string
	EvidenceAssetKeys []string
	Status            string
	ReviewNote        string
	ReviewerAccountID string
	CreatedAt         int64
	ReviewedAt        int64
}

// SubmitApplicationInput carries validated user input for creating a verification ticket.
type SubmitApplicationInput struct {
	AccountID         string
	UID               int64
	Tier              string
	Title             string
	Category          string
	EvidenceNote      string
	EvidenceAssetKeys []string
}

// ReviewDecisionInput carries moderator review details when approving or rejecting an application.
type ReviewDecisionInput struct {
	ReviewerAccountID string
	ReviewNote        string
	ExpiresAt         int64 // optional UnixMilli; 0 means permanent
}

// GrantInput carries validated direct-grant parameters from an administrator.
type GrantInput struct {
	AccountID string
	UID       int64
	Tier      string
	Title     string
	Category  string
	GrantedBy string
	ExpiresAt int64 // optional UnixMilli; 0 means permanent
}

// ListApplicationsQuery filters and paginates official verification applications.
type ListApplicationsQuery struct {
	Status   string
	Tier     string
	UID      int64
	Query    string
	Page     int
	PageSize int
}

// ListVerificationsQuery filters and paginates active official verification holders.
type ListVerificationsQuery struct {
	Tier     string
	UID      int64
	Query    string
	Page     int
	PageSize int
}

// Store is the persistence contract owned by domains.badges.
type Store interface {
	BadgeReader
	SubmitApplication(ctx context.Context, in SubmitApplicationInput) (Application, error)
	GetMe(ctx context.Context, accountID string) (*Verification, []Application, error)
	ListApplications(ctx context.Context, q ListApplicationsQuery) ([]Application, int64, error)
	ApproveApplication(ctx context.Context, applicationID string, in ReviewDecisionInput) (Application, Verification, error)
	RejectApplication(ctx context.Context, applicationID string, in ReviewDecisionInput) (Application, error)
	Grant(ctx context.Context, in GrantInput) (Verification, error)
	Revoke(ctx context.Context, accountID string) (bool, error)
	AnonymizeAccount(ctx context.Context, accountID string) error
	ExportAccountData(ctx context.Context, accountID string) ([]byte, error)
}
