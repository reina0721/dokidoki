package httpapi

import "github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/api"

type createWebhookRequest struct {
	Name      string   `json:"name"`
	TargetURL string   `json:"targetUrl"`
	Events    []string `json:"events"`
	Enabled   *bool    `json:"enabled,omitempty"`
}

type patchWebhookRequest struct {
	Name      *string  `json:"name,omitempty"`
	TargetURL *string  `json:"targetUrl,omitempty"`
	Events    []string `json:"events,omitempty"`
	HasEvents bool     `json:"-"`
	Enabled   *bool    `json:"enabled,omitempty"`
}

type webhookDTO struct {
	ID               string   `json:"id"`
	OwnerType        string   `json:"ownerType"`
	OwnerID          string   `json:"ownerId"`
	CreatorAccountID string   `json:"creatorAccountId,omitempty"`
	Name             string   `json:"name"`
	TargetURL        string   `json:"targetUrl"`
	Events           []string `json:"events"`
	Enabled          bool     `json:"enabled"`
	CreatedAt        int64    `json:"createdAt"`
	UpdatedAt        int64    `json:"updatedAt"`
}

type createWebhookResponse struct {
	Webhook       webhookDTO `json:"webhook"`
	SigningSecret string     `json:"signingSecret"`
}

type webhookListResponse struct {
	Items []webhookDTO `json:"items"`
}

type deliveryDTO struct {
	ID          string `json:"id"`
	WebhookID   string `json:"webhookId"`
	Event       string `json:"event"`
	Status      string `json:"status"`
	Attempts    int    `json:"attempts"`
	StatusCode  int    `json:"statusCode"`
	LatencyMs   int64  `json:"latencyMs"`
	OutcomeCode string `json:"outcomeCode"`
	NextRetryAt *int64 `json:"nextRetryAt,omitempty"`
	DeliveredAt *int64 `json:"deliveredAt,omitempty"`
	CreatedAt   int64  `json:"createdAt"`
	UpdatedAt   int64  `json:"updatedAt"`
}

type deliveryListResponse struct {
	Items []deliveryDTO `json:"items"`
}

type createBotRequest struct {
	Handle          string   `json:"handle"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	CallbackURL     string   `json:"callbackUrl,omitempty"`
	SigningSecret   string   `json:"signingSecret,omitempty"`
	AllowedCommands []string `json:"allowedCommands"`
	Active          *bool    `json:"active,omitempty"`
}

type patchBotRequest struct {
	Name            *string  `json:"name,omitempty"`
	Description     *string  `json:"description,omitempty"`
	CallbackURL     *string  `json:"callbackUrl,omitempty"`
	AllowedCommands []string `json:"allowedCommands,omitempty"`
	Active          *bool    `json:"active,omitempty"`
	RotateSecret    bool     `json:"rotateSecret,omitempty"`
}

type botDTO struct {
	ID              string   `json:"id"`
	Handle          string   `json:"handle"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	CallbackURL     string   `json:"callbackUrl,omitempty"`
	SigningSecret   string   `json:"signingSecret,omitempty"`
	AllowedCommands []string `json:"allowedCommands"`
	Active          bool     `json:"active"`
	CreatedAt       int64    `json:"createdAt"`
	UpdatedAt       int64    `json:"updatedAt"`
}

type adminPatchWebhookRequest struct {
	Enabled *bool `json:"enabled"`
}

type adminWebhookDTO struct {
	webhookDTO
	FailedCount        int    `json:"failedCount"`
	RetryingCount      int    `json:"retryingCount"`
	SucceededCount     int    `json:"succeededCount"`
	LastDeliveryStatus string `json:"lastDeliveryStatus,omitempty"`
	LastStatusCode     int    `json:"lastStatusCode,omitempty"`
	LastDeliveredAt    *int64 `json:"lastDeliveredAt,omitempty"`
}

type feedItemDTO struct {
	ItemID      string `json:"itemId"`
	Scope       string `json:"scope"`
	ScopeRef    string `json:"scopeRef"`
	Title       string `json:"title"`
	Summary     string `json:"summary,omitempty"`
	LinkPath    string `json:"linkPath,omitempty"`
	AuthorName  string `json:"authorName,omitempty"`
	VideoRef    string `json:"videoRef,omitempty"`
	PublishedAt int64  `json:"publishedAt"`
	UpdatedAt   int64  `json:"updatedAt"`
}

type createBotResponse struct {
	Bot           botDTO `json:"bot"`
	SigningSecret string `json:"signingSecret,omitempty"`
}

type botListResponse struct {
	Items []botDTO `json:"items"`
}

type invokeBotCommandRequest struct {
	Command     string `json:"command"`
	Args        string `json:"args,omitempty"`
	ContextType string `json:"contextType,omitempty"`
	ContextID   string `json:"contextId,omitempty"`
}

type botCommandResponse struct {
	InvocationID string `json:"invocationId"`
	BotID        string `json:"botId"`
	BotHandle    string `json:"botHandle"`
	Command      string `json:"command"`
	Status       string `json:"status"`
	StatusCode   int    `json:"statusCode"`
	Output       string `json:"output"`
	LatencyMs    int64  `json:"latencyMs"`
	CreatedAt    int64  `json:"createdAt"`
}

type seedFeedItemRequest struct {
	ItemID      string `json:"itemId,omitempty"`
	Scope       string `json:"scope"`
	ScopeRef    string `json:"scopeRef"`
	Title       string `json:"title"`
	Summary     string `json:"summary,omitempty"`
	ContentHTML string `json:"contentHtml,omitempty"`
	LinkPath    string `json:"linkPath,omitempty"`
	AuthorName  string `json:"authorName,omitempty"`
	VideoRef    string `json:"videoRef,omitempty"`
	PublishedAt *int64 `json:"publishedAt,omitempty"`
}

type seedFeedItemResponse struct {
	ItemID      string `json:"itemId"`
	Scope       string `json:"scope"`
	ScopeRef    string `json:"scopeRef"`
	Title       string `json:"title"`
	LinkPath    string `json:"linkPath"`
	PublishedAt int64  `json:"publishedAt"`
}

func toWebhookDTO(w api.WebhookRecord) webhookDTO {
	events := w.Events
	if events == nil {
		events = []string{}
	}
	return webhookDTO{
		ID:               w.WebhookID,
		OwnerType:        w.OwnerType,
		OwnerID:          w.OwnerID,
		CreatorAccountID: w.CreatorAccountID,
		Name:             w.Name,
		TargetURL:        w.TargetURL,
		Events:           events,
		Enabled:          w.Enabled,
		CreatedAt:        w.CreatedAt,
		UpdatedAt:        w.UpdatedAt,
	}
}

func toDeliveryDTO(d api.WebhookDelivery) deliveryDTO {
	return deliveryDTO{
		ID:          d.DeliveryID,
		WebhookID:   d.WebhookID,
		Event:       d.Event,
		Status:      d.Status,
		Attempts:    d.Attempts,
		StatusCode:  d.StatusCode,
		LatencyMs:   d.LatencyMs,
		OutcomeCode: d.OutcomeCode,
		NextRetryAt: d.NextRetryAt,
		DeliveredAt: d.DeliveredAt,
		CreatedAt:   d.CreatedAt,
		UpdatedAt:   d.UpdatedAt,
	}
}

func toBotDTO(b api.BotRecord, includeCallback bool) botDTO {
	cmds := b.AllowedCommands
	if cmds == nil {
		cmds = []string{}
	}
	cb := ""
	if includeCallback {
		cb = b.CallbackURL
	}
	return botDTO{
		ID:              b.BotID,
		Handle:          b.Handle,
		Name:            b.Name,
		Description:     b.Summary,
		CallbackURL:     cb,
		AllowedCommands: cmds,
		Active:          b.Active,
		CreatedAt:       b.CreatedAt,
		UpdatedAt:       b.UpdatedAt,
	}
}
