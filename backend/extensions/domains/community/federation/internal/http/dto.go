package httpapi

import "github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/api"

type webfingerLinkDTO struct {
	Rel  string `json:"rel"`
	Type string `json:"type,omitempty"`
	Href string `json:"href"`
}

type webfingerJRD struct {
	Subject string             `json:"subject"`
	Aliases []string           `json:"aliases,omitempty"`
	Links   []webfingerLinkDTO `json:"links"`
}

type atprotoResolveHandleDTO struct {
	DID string `json:"did"`
}

type activityPubPublicKeyDTO struct {
	ID           string `json:"id"`
	Owner        string `json:"owner"`
	PublicKeyPEM string `json:"publicKeyPem"`
}

type activityPubPersonDTO struct {
	Context           []string                `json:"@context"`
	ID                string                  `json:"id"`
	Type              string                  `json:"type"`
	PreferredUsername string                  `json:"preferredUsername"`
	Name              string                  `json:"name"`
	Summary           string                  `json:"summary,omitempty"`
	Inbox             string                  `json:"inbox"`
	Outbox            string                  `json:"outbox"`
	Followers         string                  `json:"followers"`
	Following         string                  `json:"following"`
	PublicKey         activityPubPublicKeyDTO `json:"publicKey"`
}

type orderedCollectionDTO struct {
	Context      string `json:"@context"`
	ID           string `json:"id"`
	Type         string `json:"type"`
	TotalItems   int64  `json:"totalItems"`
	OrderedItems []any  `json:"orderedItems"`
}

type inboxActivityPayload struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Actor   string `json:"actor"`
	Object  any    `json:"object"`
	Summary string `json:"summary,omitempty"`
	Content string `json:"content,omitempty"`
}

type updateMyFederationRequest struct {
	Enabled     bool   `json:"enabled"`
	Handle      string `json:"handle"`
	DisplayName string `json:"displayName,omitempty"`
	Summary     string `json:"summary,omitempty"`
}

type myFederationDTO struct {
	Enabled        bool   `json:"enabled"`
	InstanceDomain string `json:"instanceDomain"`
	Handle         string `json:"handle,omitempty"`
	DisplayName    string `json:"displayName,omitempty"`
	Summary        string `json:"summary,omitempty"`
	ActorURI       string `json:"actorUri,omitempty"`
	DID            string `json:"did,omitempty"`
	PublicKeyPEM   string `json:"publicKeyPem,omitempty"`
	UpdatedAt      int64  `json:"updatedAt,omitempty"`
}

type publishActivityRequest struct {
	Content   string `json:"content"`
	Summary   string `json:"summary,omitempty"`
	InReplyTo string `json:"inReplyTo,omitempty"`
}

type publishActivityResponse struct {
	ActivityID        string `json:"activityId"`
	ObjectID          string `json:"objectId"`
	Type              string `json:"type"`
	QueuedDeliveries  int    `json:"queuedDeliveries"`
	CreatedAt         int64  `json:"createdAt"`
}

type upsertDomainPolicyRequest struct {
	Action string `json:"action"`
	Reason string `json:"reason,omitempty"`
}

type domainPolicyDTO struct {
	Domain    string `json:"domain"`
	Action    string `json:"action"`
	Reason    string `json:"reason,omitempty"`
	UpdatedBy string `json:"updatedBy,omitempty"`
	UpdatedAt int64  `json:"updatedAt"`
}

type domainPolicyListResponse struct {
	Items []domainPolicyDTO `json:"items"`
}

type adminActorDTO struct {
	AccountID     string `json:"accountId"`
	UID           int64  `json:"uid"`
	Handle        string `json:"handle"`
	DisplayName   string `json:"displayName,omitempty"`
	Summary       string `json:"summary,omitempty"`
	Enabled       bool   `json:"enabled"`
	ActorURI      string `json:"actorUri"`
	DID           string `json:"did,omitempty"`
	FollowerCount int64  `json:"followerCount"`
	OutboxCount   int64  `json:"outboxCount"`
	CreatedAt     int64  `json:"createdAt"`
	UpdatedAt     int64  `json:"updatedAt"`
}

func toDomainPolicyDTO(p api.DomainPolicy) domainPolicyDTO {
	return domainPolicyDTO{
		Domain:    p.Domain,
		Action:    p.Action,
		Reason:    p.Reason,
		UpdatedBy: p.UpdatedBy,
		UpdatedAt: p.UpdatedAt,
	}
}
