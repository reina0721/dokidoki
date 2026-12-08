// Package entitlement defines storage- and domain-neutral value types and passive
// provider contribution slots for cross-genre access gating (creator sponsorships,
// platform VIP, paid columns/courses/PPV), high-bitrate stream policy, and mandatory
// commercial promotion disclosure.
package entitlement

import "context"

const (
	GatePublic       = "public"
	GateSponsorsOnly = "sponsors_only"
	GateVIPOnly      = "vip_only"
	GatePaid         = "paid"
)

// WorkAccessRequest asks whether ViewerAccountID may access a gated work or chapter.
type WorkAccessRequest struct {
	ViewerAccountID  string
	CreatorAccountID string
	WorkKind         string // "video", "moment", "article", "visual_work", "course_chapter"
	WorkID           string
	ChapterID        string
	RequiredGate     string // GateSponsorsOnly, GateVIPOnly, GatePaid
	RequiredTierID   string // Optional minimum sponsorship tier ID
	IsTrialPreview   bool
}

// WorkAccessDecision summarizes the access evaluation result for a viewer.
type WorkAccessDecision struct {
	Allowed               bool
	Reason                string // "ok", "trial_preview", "owner", "vip_required", "sponsor_required", "purchase_required", "entitlement_unavailable"
	MatchedSource         string // "owner", "trial", "sponsorship", "vip", "paid_purchase"
	AllowOriginalDownload bool
	RequiredOfferingID    string
	RequiredTierID        string
}

// PlaybackPolicy controls video rendition access (high-bitrate / 60fps / 4K / HDR).
type PlaybackPolicy struct {
	IsVIP          bool
	IsSponsor      bool
	VIPMinHeight   int
	VIPMinFPS      int
	VIPRequiresHDR bool
	AllowHDR       bool
	MaxHeight      int
	MaxFPS         int
}

// CommercialDisclosure captures mandatory sponsorship/brand-deal disclosure state for a work.
type CommercialDisclosure struct {
	ContainsCommercialPromotion bool
	DisclosureLabel             string
	BrandDealID                 string
	BrandName                   string
	Locked                      bool
}

// Provider is contributed passively by commerce leaves (such as storefront for VIP
// and paid columns/courses/PPV) to slot "commerce.entitlement-providers@1".
type Provider struct {
	Name              string
	CheckWorkAccess   func(ctx context.Context, req WorkAccessRequest) (WorkAccessDecision, bool, error)
	GetPlaybackPolicy func(ctx context.Context, viewerAccountID, creatorAccountID, videoUUID string) (PlaybackPolicy, bool, error)
}

// ProviderSink collects passive entitlement providers during assembly.
type ProviderSink interface {
	AddEntitlementProvider(Provider) error
}

// Evaluator is the unified read-only entitlement guard ("commerce.entitlements@1")
// consumed optionally by content and playback leaves.
type Evaluator interface {
	CheckWorkAccess(ctx context.Context, req WorkAccessRequest) (WorkAccessDecision, error)
	GetPlaybackPolicy(ctx context.Context, viewerAccountID, creatorAccountID, videoUUID string) (PlaybackPolicy, error)
}
