package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/api"
)

type actorDoc struct {
	AccountID     string `store:"accountId"`
	UID           int64  `store:"uid"`
	Handle        string `store:"handle"`
	HandleLower   string `store:"handleLower"`
	DisplayName   string `store:"displayName"`
	Summary       string `store:"summary"`
	Enabled       bool   `store:"enabled"`
	PublicKeyPEM  string `store:"publicKeyPem"`
	PrivateKeyPEM string `store:"privateKeyPem"`
	DID           string `store:"did,omitempty"`
	CreatedAt     int64  `store:"createdAt"`
	UpdatedAt     int64  `store:"updatedAt"`
}

func (d actorDoc) toAPI() api.ActorRecord {
	return api.ActorRecord{
		AccountID:     d.AccountID,
		UID:           d.UID,
		Handle:        d.Handle,
		DisplayName:   d.DisplayName,
		Summary:       d.Summary,
		Enabled:       d.Enabled,
		PublicKeyPEM:  d.PublicKeyPEM,
		PrivateKeyPEM: d.PrivateKeyPEM,
		DID:           d.DID,
		CreatedAt:     d.CreatedAt,
		UpdatedAt:     d.UpdatedAt,
	}
}

type followerDoc struct {
	FollowID         string `store:"followId,omitempty"`
	AcceptPending    bool   `store:"acceptPending,omitempty"`
	LocalHandle      string `store:"localHandle"`
	LocalHandleLower string `store:"localHandleLower"`
	RemoteActorID    string `store:"remoteActorId"`
	RemoteInboxURL   string `store:"remoteInboxUrl"`
	RemoteDomain     string `store:"remoteDomain"`
	Status           string `store:"status"`
	CreatedAt        int64  `store:"createdAt"`
	UpdatedAt        int64  `store:"updatedAt"`
}

func (d followerDoc) toAPI() api.FollowerRecord {
	return api.FollowerRecord{
		FollowID:       d.FollowID,
		LocalHandle:    d.LocalHandle,
		RemoteActorID:  d.RemoteActorID,
		RemoteInboxURL: d.RemoteInboxURL,
		RemoteDomain:   d.RemoteDomain,
		Status:         d.Status,
		CreatedAt:      d.CreatedAt,
		UpdatedAt:      d.UpdatedAt,
	}
}

type activityDoc struct {
	ActivityID       string `store:"activityId"`
	LocalHandle      string `store:"localHandle"`
	LocalHandleLower string `store:"localHandleLower"`
	AccountID        string `store:"accountId"`
	Direction        string `store:"direction"`
	ActivityType     string `store:"activityType"`
	ActorURI         string `store:"actorUri"`
	ObjectID         string `store:"objectId"`
	RemoteDomain     string `store:"remoteDomain,omitempty"`
	Content          string `store:"content,omitempty"`
	Summary          string `store:"summary,omitempty"`
	InReplyTo        string `store:"inReplyTo,omitempty"`
	RawPayload       []byte `store:"rawPayload,omitempty"`
	DeliveryStatus   string `store:"deliveryStatus,omitempty"`
	CreatedAt        int64  `store:"createdAt"`
}

func (d activityDoc) toAPI() api.ActivityRecord {
	return api.ActivityRecord{
		ActivityID:     d.ActivityID,
		LocalHandle:    d.LocalHandle,
		AccountID:      d.AccountID,
		Direction:      d.Direction,
		ActivityType:   d.ActivityType,
		ActorURI:       d.ActorURI,
		ObjectID:       d.ObjectID,
		RemoteDomain:   d.RemoteDomain,
		Content:        d.Content,
		Summary:        d.Summary,
		InReplyTo:      d.InReplyTo,
		RawPayload:     slices.Clone(d.RawPayload),
		DeliveryStatus: d.DeliveryStatus,
		CreatedAt:      d.CreatedAt,
	}
}

type domainPolicyDoc struct {
	Domain    string `store:"domain"`
	Action    string `store:"action"`
	Reason    string `store:"reason"`
	UpdatedBy string `store:"updatedBy"`
	UpdatedAt int64  `store:"updatedAt"`
}

func (d domainPolicyDoc) toAPI() api.DomainPolicy {
	return api.DomainPolicy{
		Domain:    d.Domain,
		Action:    d.Action,
		Reason:    d.Reason,
		UpdatedBy: d.UpdatedBy,
		UpdatedAt: d.UpdatedAt,
	}
}
