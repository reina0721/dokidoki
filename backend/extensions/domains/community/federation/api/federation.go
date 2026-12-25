// Package api defines vendor-neutral domain models, errors, and narrow ports
// for the optional ActivityPub and AT Protocol federation bridge (domains.federation).
package api

import (
	"context"
	"errors"
	"time"
)

const (
	DirectionInbound  = "inbound"
	DirectionOutbound = "outbound"

	FollowerStatusPending  = "pending"
	FollowerStatusAccepted = "accepted"

	DomainActionAllow   = "allow"
	DomainActionBlock   = "block"
	DomainActionSilence = "silence"
)

var (
	ErrDisabled         = errors.New("federation is disabled")
	ErrAtprotoDisabled  = errors.New("atproto bridge is disabled")
	ErrNotFound         = errors.New("federation resource not found")
	ErrHandleTaken      = errors.New("federation handle already taken")
	ErrActorNotOptedIn  = errors.New("account has not opted into federation")
	ErrDomainBlocked    = errors.New("remote domain is blocked by instance policy")
	ErrUnsupportedType  = errors.New("unsupported activity type")
	ErrInvalidActivity  = errors.New("invalid inbox activity")
	ErrInvalidSignature = errors.New("invalid http signature")
)

// ActorRecord represents one opted-in local federated actor.
// PrivateKeyPEM is strictly internal for signing outbound requests and MUST NEVER be
// returned in HTTP responses or personal data exports.
type ActorRecord struct {
	AccountID     string
	UID           int64
	Handle        string
	DisplayName   string
	Summary       string
	Enabled       bool
	PublicKeyPEM  string
	PrivateKeyPEM string
	DID           string
	CreatedAt     int64
	UpdatedAt     int64
}

// UpsertActorInput holds validated local opt-in parameters.
type UpsertActorInput struct {
	AccountID     string
	UID           int64
	Handle        string
	DisplayName   string
	Summary       string
	Enabled       bool
	PublicKeyPEM  string
	PrivateKeyPEM string
	DID           string
	Now           int64
}

// FollowerRecord represents a remote federated actor following a local actor.
type FollowerRecord struct {
	FollowID       string
	LocalHandle    string
	RemoteActorID  string
	RemoteInboxURL string
	RemoteDomain   string
	Status         string
	CreatedAt      int64
	UpdatedAt      int64
}

// ActivityRecord represents one persisted inbound or outbound ActivityPub activity.
type ActivityRecord struct {
	ActivityID     string
	LocalHandle    string
	AccountID      string
	Direction      string
	ActivityType   string
	ActorURI       string
	ObjectID       string
	RemoteDomain   string
	Content        string
	Summary        string
	InReplyTo      string
	RawPayload     []byte
	DeliveryStatus string
	CreatedAt      int64
}

// DomainPolicy represents an admin instance defederation rule.
type DomainPolicy struct {
	Domain    string
	Action    string // "allow", "block", "silence"
	Reason    string
	UpdatedBy string
	UpdatedAt int64
}

// DomainDecision captures the evaluated access policy for a remote domain.
type DomainDecision struct {
	Allowed  bool
	Silenced bool
	Action   string
}

// InboxActivityInput carries validated inbound ActivityPub inbox fields.
type InboxActivityInput struct {
	ObjectType     string
	ObjectActor    string
	ObjectTarget   string
	LocalHandle    string
	ActivityID     string
	ActivityType   string
	RemoteActorID  string
	RemoteInboxURL string
	RemoteDomain   string
	ObjectID       string
	Content        string
	Summary        string
	InReplyTo      string
	RawPayload     []byte
}

// PublishNoteInput carries authenticated user input for publishing a federated Create/Note.
type PublishNoteInput struct {
	AccountID string
	Content   string
	Summary   string
	InReplyTo string
}

// ExportBundle aggregates account-owned federation data for GDPR/personal export.
// PrivateKeyPEM is explicitly excluded by the exporter.
type ExportBundle struct {
	Actor      *ActorRecord
	Followers  []FollowerRecord
	Activities []ActivityRecord
}

// SignedDeliverFunc signs and dispatches an ActivityPub POST request to a remote inbox.
// Implemented in the root package using github.com/go-fed/httpsig + outboundhttp.safe-client@1.
type SignedDeliverFunc func(ctx context.Context, inboxURL, keyID, privateKeyPEM string, body []byte, now time.Time) (statusCode int, err error)

// RemoteKey binds a signing key to its owner's advertised delivery address.
type RemoteKey struct {
	PublicKeyPEM string
	InboxURL     string
}

// RemoteKeyFetcher validates the actor document against the requested key ID.
type RemoteKeyFetcher func(ctx context.Context, keyID string) (RemoteKey, error)

// AdminListActorsQuery filters local federated actor directory listings.
type AdminListActorsQuery struct {
	Enabled  *bool
	Query    string
	Page     int
	PageSize int
}

// Store defines persistence operations owned by domains.federation.
type Store interface {
	UpsertActor(ctx context.Context, in UpsertActorInput) (ActorRecord, error)
	GetActorByAccount(ctx context.Context, accountID string) (ActorRecord, bool, error)
	GetActorByHandle(ctx context.Context, handle string) (ActorRecord, bool, error)
	ListActors(ctx context.Context, q AdminListActorsQuery) ([]ActorRecord, int64, error)
	DisableActorByHandle(ctx context.Context, handle string, now int64) (ActorRecord, error)

	ApplyInbox(ctx context.Context, rec ActivityRecord, inboxURL string) (acceptPending bool, err error)
	MarkAcceptQueued(ctx context.Context, rec ActivityRecord) error
	ListFollowers(ctx context.Context, localHandle string, limit int) ([]FollowerRecord, error)
	CountFollowers(ctx context.Context, localHandle string) (int64, error)

	SaveActivity(ctx context.Context, rec ActivityRecord) (bool, error)
	ListOutboxActivities(ctx context.Context, localHandle string, limit int) ([]ActivityRecord, error)
	CountOutboxActivities(ctx context.Context, localHandle string) (int64, error)

	ListDomainPolicies(ctx context.Context) ([]DomainPolicy, error)
	GetDomainPolicy(ctx context.Context, domain string) (DomainPolicy, bool, error)
	UpsertDomainPolicy(ctx context.Context, p DomainPolicy) (DomainPolicy, error)
	DeleteDomainPolicy(ctx context.Context, domain string) error

	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}

// Engine executes domain policy checks, ActivityPub inbox/outbox workflows, and signed deliveries.
type Engine interface {
	EvaluateDomain(ctx context.Context, domain string) (DomainDecision, error)
	OptInOrUpdate(ctx context.Context, accountID string, uid int64, enabled bool, handle, displayName, summary string) (ActorRecord, error)
	ProcessInboxActivity(ctx context.Context, in InboxActivityInput) (ActivityRecord, error)
	PublishNote(ctx context.Context, in PublishNoteInput) (ActivityRecord, int, error)
	DeliverJob(ctx context.Context, payload []byte) error
	FetchRemotePublicKey(ctx context.Context, keyID string) (RemoteKey, error)
}
