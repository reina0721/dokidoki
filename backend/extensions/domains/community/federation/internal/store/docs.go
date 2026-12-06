package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/api"
)

type actorDoc struct {
	AccountID     string `bson:"accountId"`
	UID           int64  `bson:"uid"`
	Handle        string `bson:"handle"`
	HandleLower   string `bson:"handleLower"`
	DisplayName   string `bson:"displayName"`
	Summary       string `bson:"summary"`
	Enabled       bool   `bson:"enabled"`
	PublicKeyPEM  string `bson:"publicKeyPem"`
	PrivateKeyPEM string `bson:"privateKeyPem"`
	DID           string `bson:"did,omitempty"`
	CreatedAt     int64  `bson:"createdAt"`
	UpdatedAt     int64  `bson:"updatedAt"`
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
	LocalHandle      string `bson:"localHandle"`
	LocalHandleLower string `bson:"localHandleLower"`
	RemoteActorID    string `bson:"remoteActorId"`
	RemoteInboxURL   string `bson:"remoteInboxUrl"`
	RemoteDomain     string `bson:"remoteDomain"`
	Status           string `bson:"status"`
	CreatedAt        int64  `bson:"createdAt"`
	UpdatedAt        int64  `bson:"updatedAt"`
}

func (d followerDoc) toAPI() api.FollowerRecord {
	return api.FollowerRecord{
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
	ActivityID       string `bson:"activityId"`
	LocalHandle      string `bson:"localHandle"`
	LocalHandleLower string `bson:"localHandleLower"`
	AccountID        string `bson:"accountId"`
	Direction        string `bson:"direction"`
	ActivityType     string `bson:"activityType"`
	ActorURI         string `bson:"actorUri"`
	ObjectID         string `bson:"objectId"`
	RemoteDomain     string `bson:"remoteDomain,omitempty"`
	Content          string `bson:"content,omitempty"`
	Summary          string `bson:"summary,omitempty"`
	InReplyTo        string `bson:"inReplyTo,omitempty"`
	RawPayload       []byte `bson:"rawPayload,omitempty"`
	DeliveryStatus   string `bson:"deliveryStatus,omitempty"`
	CreatedAt        int64  `bson:"createdAt"`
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
	Domain    string `bson:"domain"`
	Action    string `bson:"action"`
	Reason    string `bson:"reason"`
	UpdatedBy string `bson:"updatedBy"`
	UpdatedAt int64  `bson:"updatedAt"`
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
