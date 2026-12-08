package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/api"
)

type webhookDoc struct {
	// Positive slots reserve creator or active circle capacity. Negative slots bound disabled circle subscriptions.
	QuotaSlot        int      `store:"quotaSlot,omitempty"`
	WebhookID        string   `store:"webhookId"`
	OwnerType        string   `store:"ownerType"`
	OwnerID          string   `store:"ownerId"`
	CreatorAccountID string   `store:"creatorAccountId"`
	Name             string   `store:"name"`
	TargetURL        string   `store:"targetUrl"`
	Events           []string `store:"events"`
	SigningSecret    string   `store:"signingSecret"`
	Enabled          bool     `store:"enabled"`
	CreatedAt        int64    `store:"createdAt"`
	UpdatedAt        int64    `store:"updatedAt"`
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
		Enabled:          d.Enabled && (d.OwnerType != api.OwnerCircle || d.QuotaSlot > 0),
		CreatedAt:        d.CreatedAt,
		UpdatedAt:        d.UpdatedAt,
	}
}

type webhookDeliveryDoc struct {
	DeliveryID  string `store:"deliveryId"`
	WebhookID   string `store:"webhookId"`
	Event       string `store:"event"`
	Payload     []byte `store:"payload"`
	Status      string `store:"status"`
	Attempts    int    `store:"attempts"`
	StatusCode  int    `store:"statusCode"`
	LatencyMs   int64  `store:"latencyMs"`
	OutcomeCode string `store:"outcomeCode"`
	NextRetryAt *int64 `store:"nextRetryAt,omitempty"`
	DeliveredAt *int64 `store:"deliveredAt,omitempty"`
	CreatedAt   int64  `store:"createdAt"`
	UpdatedAt   int64  `store:"updatedAt"`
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
	BotID           string   `store:"botId"`
	Handle          string   `store:"handle"`
	HandleLower     string   `store:"handleLower"`
	Name            string   `store:"name"`
	Summary         string   `store:"summary"`
	CallbackURL     string   `store:"callbackUrl"`
	SigningSecret   string   `store:"signingSecret"`
	AllowedCommands []string `store:"allowedCommands"`
	Active          bool     `store:"active"`
	CreatedBy       string   `store:"createdBy"`
	CreatedAt       int64    `store:"createdAt"`
	UpdatedAt       int64    `store:"updatedAt"`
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
	InvocationID   string `store:"invocationId"`
	BotID          string `store:"botId"`
	BotHandle      string `store:"botHandle"`
	ActorAccountID string `store:"actorAccountId"`
	ActorUID       int64  `store:"actorUid"`
	Command        string `store:"command"`
	Args           string `store:"args"`
	ContextType    string `store:"contextType"`
	ContextID      string `store:"contextId"`
	Status         string `store:"status"`
	StatusCode     int    `store:"statusCode"`
	OutputText     string `store:"outputText"`
	LatencyMs      int64  `store:"latencyMs"`
	CreatedAt      int64  `store:"createdAt"`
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
	ItemID      string `store:"itemId"`
	Scope       string `store:"scope"`
	ScopeRef    string `store:"scopeRef"`
	Title       string `store:"title"`
	Summary     string `store:"summary"`
	ContentHTML string `store:"contentHtml"`
	LinkPath    string `store:"linkPath"`
	AuthorName  string `store:"authorName"`
	VideoRef    string `store:"videoRef,omitempty"`
	PublishedAt int64  `store:"publishedAt"`
	UpdatedAt   int64  `store:"updatedAt"`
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
