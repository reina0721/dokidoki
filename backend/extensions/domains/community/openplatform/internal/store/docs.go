package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/api"
)

type webhookDoc struct {
	WebhookID        string   `bson:"webhookId"`
	OwnerType        string   `bson:"ownerType"`
	OwnerID          string   `bson:"ownerId"`
	CreatorAccountID string   `bson:"creatorAccountId"`
	Name             string   `bson:"name"`
	TargetURL        string   `bson:"targetUrl"`
	Events           []string `bson:"events"`
	SigningSecret    string   `bson:"signingSecret"`
	Enabled          bool     `bson:"enabled"`
	CreatedAt        int64    `bson:"createdAt"`
	UpdatedAt        int64    `bson:"updatedAt"`
}

func (d webhookDoc) toAPI() api.WebhookRecord {
	return api.WebhookRecord{
		WebhookID:        d.WebhookID,
		OwnerType:        d.OwnerType,
		OwnerID:          d.OwnerID,
		CreatorAccountID: d.CreatorAccountID,
		Name:             d.Name,
		TargetURL:        d.TargetURL,
		Events:           slices.Clone(d.Events),
		SigningSecret:    d.SigningSecret,
		Enabled:          d.Enabled,
		CreatedAt:        d.CreatedAt,
		UpdatedAt:        d.UpdatedAt,
	}
}

type webhookDeliveryDoc struct {
	DeliveryID  string `bson:"deliveryId"`
	WebhookID   string `bson:"webhookId"`
	Event       string `bson:"event"`
	Payload     []byte `bson:"payload"`
	Status      string `bson:"status"`
	Attempts    int    `bson:"attempts"`
	StatusCode  int    `bson:"statusCode"`
	LatencyMs   int64  `bson:"latencyMs"`
	OutcomeCode string `bson:"outcomeCode"`
	NextRetryAt *int64 `bson:"nextRetryAt,omitempty"`
	DeliveredAt *int64 `bson:"deliveredAt,omitempty"`
	CreatedAt   int64  `bson:"createdAt"`
	UpdatedAt   int64  `bson:"updatedAt"`
}

func (d webhookDeliveryDoc) toAPI() api.WebhookDelivery {
	var nextRetry, delivered *int64
	if d.NextRetryAt != nil {
		v := *d.NextRetryAt
		nextRetry = &v
	}
	if d.DeliveredAt != nil {
		v := *d.DeliveredAt
		delivered = &v
	}
	return api.WebhookDelivery{
		DeliveryID:  d.DeliveryID,
		WebhookID:   d.WebhookID,
		Event:       d.Event,
		Payload:     slices.Clone(d.Payload),
		Status:      d.Status,
		Attempts:    d.Attempts,
		StatusCode:  d.StatusCode,
		LatencyMs:   d.LatencyMs,
		OutcomeCode: d.OutcomeCode,
		NextRetryAt: nextRetry,
		DeliveredAt: delivered,
		CreatedAt:   d.CreatedAt,
		UpdatedAt:   d.UpdatedAt,
	}
}

type botDoc struct {
	BotID           string   `bson:"botId"`
	Handle          string   `bson:"handle"`
	HandleLower     string   `bson:"handleLower"`
	Name            string   `bson:"name"`
	Summary         string   `bson:"summary"`
	CallbackURL     string   `bson:"callbackUrl"`
	SigningSecret   string   `bson:"signingSecret"`
	AllowedCommands []string `bson:"allowedCommands"`
	Active          bool     `bson:"active"`
	CreatedBy       string   `bson:"createdBy"`
	CreatedAt       int64    `bson:"createdAt"`
	UpdatedAt       int64    `bson:"updatedAt"`
}

func (d botDoc) toAPI() api.BotRecord {
	return api.BotRecord{
		BotID:           d.BotID,
		Handle:          d.Handle,
		Name:            d.Name,
		Summary:         d.Summary,
		CallbackURL:     d.CallbackURL,
		SigningSecret:   d.SigningSecret,
		AllowedCommands: slices.Clone(d.AllowedCommands),
		Active:          d.Active,
		CreatedBy:       d.CreatedBy,
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}

type botCommandDoc struct {
	InvocationID   string `bson:"invocationId"`
	BotID          string `bson:"botId"`
	BotHandle      string `bson:"botHandle"`
	ActorAccountID string `bson:"actorAccountId"`
	ActorUID       int64  `bson:"actorUid"`
	Command        string `bson:"command"`
	Args           string `bson:"args"`
	ContextType    string `bson:"contextType"`
	ContextID      string `bson:"contextId"`
	Status         string `bson:"status"`
	StatusCode     int    `bson:"statusCode"`
	OutputText     string `bson:"outputText"`
	LatencyMs      int64  `bson:"latencyMs"`
	CreatedAt      int64  `bson:"createdAt"`
}

func (d botCommandDoc) toAPI() api.BotCommandInvocation {
	return api.BotCommandInvocation{
		InvocationID:   d.InvocationID,
		BotID:          d.BotID,
		BotHandle:      d.BotHandle,
		ActorAccountID: d.ActorAccountID,
		ActorUID:       d.ActorUID,
		Command:        d.Command,
		Args:           d.Args,
		ContextType:    d.ContextType,
		ContextID:      d.ContextID,
		Status:         d.Status,
		StatusCode:     d.StatusCode,
		OutputText:     d.OutputText,
		LatencyMs:      d.LatencyMs,
		CreatedAt:      d.CreatedAt,
	}
}

type syndicationItemDoc struct {
	ItemID      string `bson:"itemId"`
	Scope       string `bson:"scope"`
	ScopeRef    string `bson:"scopeRef"`
	Title       string `bson:"title"`
	Summary     string `bson:"summary"`
	ContentHTML string `bson:"contentHtml"`
	LinkPath    string `bson:"linkPath"`
	AuthorName  string `bson:"authorName"`
	VideoRef    string `bson:"videoRef,omitempty"`
	PublishedAt int64  `bson:"publishedAt"`
	UpdatedAt   int64  `bson:"updatedAt"`
}

func (d syndicationItemDoc) toAPI() api.SyndicationRecord {
	return api.SyndicationRecord{
		ItemID:      d.ItemID,
		Scope:       d.Scope,
		ScopeRef:    d.ScopeRef,
		Title:       d.Title,
		Summary:     d.Summary,
		ContentHTML: d.ContentHTML,
		LinkPath:    d.LinkPath,
		AuthorName:  d.AuthorName,
		VideoRef:    d.VideoRef,
		PublishedAt: d.PublishedAt,
		UpdatedAt:   d.UpdatedAt,
	}
}
