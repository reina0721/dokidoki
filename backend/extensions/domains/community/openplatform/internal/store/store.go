package store

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/internal/config"
)

// OpenPlatformStore implements api.Store on engine-agnostic datastore collections owned by domains.openplatform.
type OpenPlatformStore struct {
	Store  datastore.Store
	Clock  clock.Source
	Random io.Reader
}

func (s *OpenPlatformStore) col(name string) datastore.Collection {
	return s.Store.Collection(name)
}

func (s *OpenPlatformStore) newID() (string, error) {
	return entropy.UUIDv7(s.Random)
}

func (s *OpenPlatformStore) requireStore() error {
	if s.Store == nil {
		return errors.New("openplatform datastore unavailable")
	}
	return nil
}

// --- Webhooks ---

func (s *OpenPlatformStore) CreateWebhook(ctx context.Context, in api.CreateWebhookInput) (api.WebhookRecord, error) {
	if err := s.requireStore(); err != nil {
		return api.WebhookRecord{}, err
	}
	id, err := s.newID()
	if err != nil {
		return api.WebhookRecord{}, err
	}
	doc := webhookDoc{
		WebhookID:        id,
		OwnerType:        in.OwnerType,
		OwnerID:          in.OwnerID,
		CreatorAccountID: in.CreatorAccountID,
		Name:             in.Name,
		TargetURL:        in.TargetURL,
		Events:           slices.Clone(in.Events),
		SigningSecret:    in.SigningSecret,
		Enabled:          in.Enabled,
		CreatedAt:        in.Now,
		UpdatedAt:        in.Now,
	}
	if in.MaxAllowed <= 0 {
		in.MaxAllowed = config.DefaultMaxWebhooksPerCreator
		if in.OwnerType == api.OwnerCircle {
			in.MaxAllowed = config.DefaultMaxWebhooksPerCircle
		}
	}
	// Two concurrent creators can observe the same free slot. The index arbitrates that race.
	col := s.col(colWebhooks)
	for attempt := 0; attempt <= in.MaxAllowed; attempt++ {
		slot, err := s.freeWebhookSlot(ctx, in)
		if err != nil {
			return api.WebhookRecord{}, err
		}
		doc.QuotaSlot = slot
		err = col.InsertOne(ctx, doc)
		if err == nil {
			return doc.toAPI(), nil
		}
		if !errors.Is(err, datastore.ErrDuplicateKey) {
			return api.WebhookRecord{}, err
		}
		if _, exists, err := s.GetWebhook(ctx, id); err != nil {
			return api.WebhookRecord{}, err
		} else if exists {
			return api.WebhookRecord{}, api.ErrDuplicate
		}
	}
	return api.WebhookRecord{}, api.ErrLimitReached
}

func (s *OpenPlatformStore) freeWebhookSlot(ctx context.Context, in api.CreateWebhookInput) (int, error) {
	filter := datastore.And(datastore.Eq("ownerType", in.OwnerType), datastore.Eq("ownerId", in.OwnerID))
	if in.OwnerType == api.OwnerCircle {
		// Unverified legacy records have no quotaSlot; they remain visible for removal
		// and cannot be dispatched. All verified circle hooks (enabled or disabled) share
		// one unified 1..MaxAllowed slot pool.
		filter = datastore.And(filter, datastore.Exists("quotaSlot", true))
	}
	var rows []webhookDoc
	err := s.col(colWebhooks).Find(ctx, filter, datastore.FindOptions{Projection: []string{"webhookId", "quotaSlot"}, Limit: int64(in.MaxAllowed)}, &rows)
	if err != nil {
		return 0, err
	}
	if len(rows) >= in.MaxAllowed {
		return 0, api.ErrLimitReached
	}
	used := make(map[int]bool, len(rows))
	for _, row := range rows {
		used[row.QuotaSlot] = true
	}
	for i := 1; i <= in.MaxAllowed; i++ {
		if !used[i] {
			return i, nil
		}
	}
	return 0, api.ErrLimitReached
}

func (s *OpenPlatformStore) ListWebhooks(ctx context.Context, ownerType, ownerID string) ([]api.WebhookRecord, error) {
	if err := s.requireStore(); err != nil {
		return nil, err
	}
	var rows []webhookDoc
	if err := s.col(colWebhooks).Find(
		ctx,
		datastore.And(datastore.Eq("ownerType", ownerType), datastore.Eq("ownerId", ownerID)),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}},
		&rows,
	); err != nil {
		return nil, err
	}
	out := make([]api.WebhookRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, nil
}

func (s *OpenPlatformStore) ListAdminWebhooks(ctx context.Context, q api.AdminListWebhooksQuery) ([]api.WebhookRecord, int64, error) {
	if err := s.requireStore(); err != nil {
		return nil, 0, err
	}
	page := q.Page
	if page < 1 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	var conds []datastore.Filter
	if q.OwnerType != "" && q.OwnerType != "all" {
		conds = append(conds, datastore.Eq("ownerType", q.OwnerType))
	}
	if q.Enabled != nil {
		conds = append(conds, datastore.Eq("enabled", *q.Enabled))
	}
	if needle := strings.TrimSpace(q.Query); needle != "" {
		conds = append(conds, datastore.Or(
			datastore.Contains("name", needle, true),
			datastore.Contains("targetUrl", needle, true),
			datastore.Contains("ownerId", needle, true),
		))
	}
	filter := datastore.All()
	if len(conds) > 0 {
		filter = datastore.And(conds...)
	}
	total, err := s.col(colWebhooks).Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var rows []webhookDoc
	if err := s.col(colWebhooks).Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("updatedAt"), datastore.Desc("webhookId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &rows); err != nil {
		return nil, 0, err
	}
	out := make([]api.WebhookRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, total, nil
}

func (s *OpenPlatformStore) AdminUpdateWebhookEnabled(ctx context.Context, webhookID string, enabled bool, now int64) (api.WebhookRecord, error) {
	if err := s.requireStore(); err != nil {
		return api.WebhookRecord{}, err
	}
	var doc webhookDoc
	err := s.col(colWebhooks).FindOneAndUpdate(
		ctx,
		datastore.Eq("webhookId", webhookID),
		datastore.NewMutation().Set("enabled", enabled).Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.WebhookRecord{}, api.ErrNotFound
	}
	if err != nil {
		return api.WebhookRecord{}, err
	}
	return doc.toAPI(), nil
}

func (s *OpenPlatformStore) GetWebhook(ctx context.Context, webhookID string) (api.WebhookRecord, bool, error) {
	if err := s.requireStore(); err != nil {
		return api.WebhookRecord{}, false, err
	}
	if webhookID == "" {
		return api.WebhookRecord{}, false, nil
	}
	var doc webhookDoc
	err := s.col(colWebhooks).FindOne(ctx, datastore.Eq("webhookId", webhookID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.WebhookRecord{}, false, nil
	}
	if err != nil {
		return api.WebhookRecord{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *OpenPlatformStore) UpdateWebhook(ctx context.Context, webhookID, ownerType, ownerID string, in api.UpdateWebhookInput) (api.WebhookRecord, error) {
	if err := s.requireStore(); err != nil {
		return api.WebhookRecord{}, err
	}
	if ownerType != api.OwnerCreator {
		return api.WebhookRecord{}, api.ErrNotFound
	}
	mut := datastore.NewMutation().Set("updatedAt", in.Now)
	if in.Name != nil {
		mut = mut.Set("name", *in.Name)
	}
	if in.TargetURL != nil {
		mut = mut.Set("targetUrl", *in.TargetURL)
	}
	if in.HasEvents {
		mut = mut.Set("events", slices.Clone(in.Events))
	}
	if in.Enabled != nil {
		mut = mut.Set("enabled", *in.Enabled)
	}
	var doc webhookDoc
	err := s.col(colWebhooks).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("webhookId", webhookID),
			datastore.Eq("ownerType", ownerType),
			datastore.Eq("ownerId", ownerID),
		),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.WebhookRecord{}, api.ErrNotFound
	}
	if err != nil {
		return api.WebhookRecord{}, err
	}
	return doc.toAPI(), nil
}

func (s *OpenPlatformStore) DeleteWebhook(ctx context.Context, webhookID, ownerType, ownerID string) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	return s.Store.WithinTx(ctx, func(tx context.Context) error {
		deleted, err := s.col(colWebhooks).DeleteOne(tx, datastore.And(datastore.Eq("webhookId", webhookID), datastore.Eq("ownerType", ownerType), datastore.Eq("ownerId", ownerID)))
		if err != nil {
			return err
		}
		if deleted == 0 {
			return api.ErrNotFound
		}
		_, err = s.col(colWebhookDeliveries).DeleteMany(tx, datastore.Eq("webhookId", webhookID))
		return err
	})
}

func (s *OpenPlatformStore) CreateDelivery(ctx context.Context, d api.WebhookDelivery) (api.WebhookDelivery, error) {
	if err := s.requireStore(); err != nil {
		return api.WebhookDelivery{}, err
	}
	if d.DeliveryID == "" {
		id, err := s.newID()
		if err != nil {
			return api.WebhookDelivery{}, err
		}
		d.DeliveryID = id
	}
	doc := webhookDeliveryDoc{
		DeliveryID:  d.DeliveryID,
		WebhookID:   d.WebhookID,
		Event:       d.Event,
		Payload:     slices.Clone(d.Payload),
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
	if err := s.col(colWebhookDeliveries).InsertOne(ctx, doc); err != nil {
		return api.WebhookDelivery{}, err
	}
	return doc.toAPI(), nil
}

func (s *OpenPlatformStore) GetDelivery(ctx context.Context, deliveryID string) (api.WebhookDelivery, bool, error) {
	if err := s.requireStore(); err != nil {
		return api.WebhookDelivery{}, false, err
	}
	var doc webhookDeliveryDoc
	err := s.col(colWebhookDeliveries).FindOne(ctx, datastore.Eq("deliveryId", deliveryID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.WebhookDelivery{}, false, nil
	}
	if err != nil {
		return api.WebhookDelivery{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *OpenPlatformStore) UpdateDeliveryAttempt(ctx context.Context, deliveryID string, status string, attempts int, statusCode int, latencyMs int64, outcomeCode string, nextRetryAt, deliveredAt *int64, now int64) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	mut := datastore.NewMutation().
		Set("status", status).
		Set("attempts", attempts).
		Set("statusCode", statusCode).
		Set("latencyMs", latencyMs).
		Set("outcomeCode", outcomeCode).
		Set("updatedAt", now)
	if nextRetryAt != nil {
		mut = mut.Set("nextRetryAt", *nextRetryAt)
	} else {
		mut = mut.Unset("nextRetryAt")
	}
	if deliveredAt != nil {
		mut = mut.Set("deliveredAt", *deliveredAt)
	}
	_, err := s.col(colWebhookDeliveries).UpdateOne(ctx, datastore.Eq("deliveryId", deliveryID), mut, false)
	return err
}

func (s *OpenPlatformStore) ListDeliveries(ctx context.Context, webhookID string, limit int) ([]api.WebhookDelivery, error) {
	if err := s.requireStore(); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var rows []webhookDeliveryDoc
	if err := s.col(colWebhookDeliveries).Find(
		ctx,
		datastore.Eq("webhookId", webhookID),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt")},
			Limit: int64(limit),
		},
		&rows,
	); err != nil {
		return nil, err
	}
	out := make([]api.WebhookDelivery, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, nil
}

// --- Bots ---

func (s *OpenPlatformStore) CreateBot(ctx context.Context, in api.CreateBotInput) (api.BotRecord, error) {
	if err := s.requireStore(); err != nil {
		return api.BotRecord{}, err
	}
	id, err := s.newID()
	if err != nil {
		return api.BotRecord{}, err
	}
	doc := botDoc{
		BotID:           id,
		Handle:          in.Handle,
		HandleLower:     strings.ToLower(in.Handle),
		Name:            in.Name,
		Summary:         in.Summary,
		CallbackURL:     in.CallbackURL,
		SigningSecret:   in.SigningSecret,
		AllowedCommands: slices.Clone(in.AllowedCommands),
		Active:          in.Active,
		CreatedBy:       in.CreatedBy,
		CreatedAt:       in.Now,
		UpdatedAt:       in.Now,
	}
	if err := s.col(colBots).InsertOne(ctx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.BotRecord{}, api.ErrDuplicate
		}
		return api.BotRecord{}, err
	}
	return doc.toAPI(), nil
}

func (s *OpenPlatformStore) ListBots(ctx context.Context, activeOnly bool) ([]api.BotRecord, error) {
	if err := s.requireStore(); err != nil {
		return nil, err
	}
	filter := datastore.All()
	if activeOnly {
		filter = datastore.Eq("active", true)
	}
	var rows []botDoc
	if err := s.col(colBots).Find(
		ctx,
		filter,
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}},
		&rows,
	); err != nil {
		return nil, err
	}
	out := make([]api.BotRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, nil
}

func (s *OpenPlatformStore) GetBot(ctx context.Context, botID string) (api.BotRecord, bool, error) {
	if err := s.requireStore(); err != nil {
		return api.BotRecord{}, false, err
	}
	var doc botDoc
	err := s.col(colBots).FindOne(ctx, datastore.Eq("botId", botID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.BotRecord{}, false, nil
	}
	if err != nil {
		return api.BotRecord{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *OpenPlatformStore) UpdateBot(ctx context.Context, botID string, in api.UpdateBotInput) (api.BotRecord, error) {
	if err := s.requireStore(); err != nil {
		return api.BotRecord{}, err
	}
	mut := datastore.NewMutation().Set("updatedAt", in.Now)
	if in.Name != nil {
		mut = mut.Set("name", *in.Name)
	}
	if in.Summary != nil {
		mut = mut.Set("summary", *in.Summary)
	}
	if in.CallbackURL != nil {
		mut = mut.Set("callbackUrl", *in.CallbackURL)
	}
	if in.SigningSecret != nil {
		mut = mut.Set("signingSecret", *in.SigningSecret)
	}
	if in.HasCommands {
		mut = mut.Set("allowedCommands", slices.Clone(in.AllowedCommands))
	}
	if in.Active != nil {
		mut = mut.Set("active", *in.Active)
	}
	var doc botDoc
	err := s.col(colBots).FindOneAndUpdate(
		ctx,
		datastore.Eq("botId", botID),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.BotRecord{}, api.ErrNotFound
	}
	if err != nil {
		return api.BotRecord{}, err
	}
	return doc.toAPI(), nil
}

func (s *OpenPlatformStore) DeleteBot(ctx context.Context, botID string) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	deleted, err := s.col(colBots).DeleteOne(ctx, datastore.Eq("botId", botID))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrNotFound
	}
	return nil
}

func (s *OpenPlatformStore) RecordBotInvocation(ctx context.Context, inv api.BotCommandInvocation) (api.BotCommandInvocation, error) {
	if err := s.requireStore(); err != nil {
		return api.BotCommandInvocation{}, err
	}
	if inv.InvocationID == "" {
		id, err := s.newID()
		if err != nil {
			return api.BotCommandInvocation{}, err
		}
		inv.InvocationID = id
	}
	doc := botCommandDoc{
		InvocationID:   inv.InvocationID,
		BotID:          inv.BotID,
		BotHandle:      inv.BotHandle,
		ActorAccountID: inv.ActorAccountID,
		ActorUID:       inv.ActorUID,
		Command:        inv.Command,
		Args:           inv.Args,
		ContextType:    inv.ContextType,
		ContextID:      inv.ContextID,
		Status:         inv.Status,
		StatusCode:     inv.StatusCode,
		OutputText:     inv.OutputText,
		LatencyMs:      inv.LatencyMs,
		CreatedAt:      inv.CreatedAt,
	}
	if err := s.col(colBotCommands).InsertOne(ctx, doc); err != nil {
		return api.BotCommandInvocation{}, err
	}
	return doc.toAPI(), nil
}

// --- Syndication Items ---

func (s *OpenPlatformStore) UpsertSyndicationItem(ctx context.Context, rec api.SyndicationRecord) (api.SyndicationRecord, error) {
	if err := s.requireStore(); err != nil {
		return api.SyndicationRecord{}, err
	}
	if rec.ItemID == "" {
		id, err := s.newID()
		if err != nil {
			return api.SyndicationRecord{}, err
		}
		rec.ItemID = id
	}
	doc := syndicationItemDoc{
		ItemID:      rec.ItemID,
		Scope:       rec.Scope,
		ScopeRef:    rec.ScopeRef,
		Title:       rec.Title,
		Summary:     rec.Summary,
		ContentHTML: rec.ContentHTML,
		LinkPath:    rec.LinkPath,
		AuthorName:  rec.AuthorName,
		VideoRef:    rec.VideoRef,
		PublishedAt: rec.PublishedAt,
		UpdatedAt:   rec.UpdatedAt,
	}
	_, err := s.col(colSyndicationItems).ReplaceOne(ctx, datastore.Eq("itemId", doc.ItemID), doc, true)
	if err != nil {
		return api.SyndicationRecord{}, err
	}
	return doc.toAPI(), nil
}

func (s *OpenPlatformStore) ListSyndicationItems(ctx context.Context, scope, scopeRef string, limit int) ([]api.SyndicationRecord, error) {
	if err := s.requireStore(); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var rows []syndicationItemDoc
	if err := s.col(colSyndicationItems).Find(
		ctx,
		datastore.And(datastore.Eq("scope", scope), datastore.Eq("scopeRef", scopeRef)),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("publishedAt")},
			Limit: int64(limit),
		},
		&rows,
	); err != nil {
		return nil, err
	}
	out := make([]api.SyndicationRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, nil
}

func (s *OpenPlatformStore) ListAdminSyndicationItems(ctx context.Context, q api.AdminListFeedItemsQuery) ([]api.SyndicationRecord, int64, error) {
	if err := s.requireStore(); err != nil {
		return nil, 0, err
	}
	page := q.Page
	if page < 1 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	var conds []datastore.Filter
	if q.Scope != "" && q.Scope != "all" {
		conds = append(conds, datastore.Eq("scope", q.Scope))
	}
	if q.ScopeRef != "" {
		conds = append(conds, datastore.Eq("scopeRef", q.ScopeRef))
	}
	if needle := strings.TrimSpace(q.Query); needle != "" {
		conds = append(conds, datastore.Or(
			datastore.Contains("title", needle, true),
			datastore.Contains("summary", needle, true),
			datastore.Contains("scopeRef", needle, true),
		))
	}
	filter := datastore.All()
	if len(conds) > 0 {
		filter = datastore.And(conds...)
	}
	total, err := s.col(colSyndicationItems).Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	var rows []syndicationItemDoc
	if err := s.col(colSyndicationItems).Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("publishedAt"), datastore.Desc("itemId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &rows); err != nil {
		return nil, 0, err
	}
	out := make([]api.SyndicationRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, total, nil
}

func (s *OpenPlatformStore) DeleteSyndicationItem(ctx context.Context, itemID string) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	deleted, err := s.col(colSyndicationItems).DeleteOne(ctx, datastore.Eq("itemId", itemID))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrNotFound
	}
	return nil
}

// --- Export & Cleanup ---

func (s *OpenPlatformStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	if err := s.requireStore(); err != nil {
		return api.ExportBundle{}, err
	}
	hooks, err := s.ListWebhooks(ctx, api.OwnerCreator, accountID)
	if err != nil {
		return api.ExportBundle{}, err
	}
	var rows []botCommandDoc
	if err := s.col(colBotCommands).Find(
		ctx,
		datastore.Eq("actorAccountId", accountID),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt")},
			Limit: 500,
		},
		&rows,
	); err != nil {
		return api.ExportBundle{}, err
	}
	invs := make([]api.BotCommandInvocation, 0, len(rows))
	for _, row := range rows {
		invs = append(invs, row.toAPI())
	}
	return api.ExportBundle{
		Webhooks:    hooks,
		Invocations: invs,
	}, nil
}

func (s *OpenPlatformStore) CleanupAccountData(ctx context.Context, accountID string) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	filter := datastore.Or(
		datastore.And(datastore.Eq("ownerType", api.OwnerCreator), datastore.Eq("ownerId", accountID)),
		datastore.And(datastore.Eq("ownerType", api.OwnerCircle), datastore.Eq("creatorAccountId", accountID)),
	)
	var hooks []webhookDoc
	if err := s.col(colWebhooks).Find(ctx, filter, datastore.FindOptions{Projection: []string{"webhookId", "ownerType", "ownerId"}}, &hooks); err != nil {
		return err
	}
	for _, h := range hooks {
		if err := s.DeleteWebhook(ctx, h.WebhookID, h.OwnerType, h.OwnerID); err != nil && !errors.Is(err, api.ErrNotFound) {
			return err
		}
	}
	_, err := s.col(colBotCommands).DeleteMany(ctx, datastore.Eq("actorAccountId", accountID))
	return err
}
