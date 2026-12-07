package store

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

// OpenPlatformStore implements api.Store on MongoDB collections owned by domains.openplatform.
type OpenPlatformStore struct {
	DB     docconn.Connection
	Tx     transaction.Transactor
	Clock  clock.Source
	Random io.Reader
}

func (s *OpenPlatformStore) col(name string) *mongo.Collection {
	return docconn.Database(s.DB).Collection(name, options.Collection().SetReadPreference(readpref.Primary()))
}

func (s *OpenPlatformStore) newID() (string, error) {
	return entropy.UUIDv7(s.Random)
}

func (s *OpenPlatformStore) requireDB() error {
	if s.DB == nil {
		return errors.New("openplatform store database unavailable")
	}
	return nil
}

// --- Webhooks ---

func (s *OpenPlatformStore) CreateWebhook(ctx context.Context, in api.CreateWebhookInput) (api.WebhookRecord, error) {
	if err := s.requireDB(); err != nil {
		return api.WebhookRecord{}, err
	}
	if in.MaxAllowed > 0 {
		cnt, err := s.col(colWebhooks).CountDocuments(ctx, bson.M{
			"ownerType": in.OwnerType,
			"ownerId":   in.OwnerID,
		})
		if err != nil {
			return api.WebhookRecord{}, err
		}
		if int(cnt) >= in.MaxAllowed {
			return api.WebhookRecord{}, api.ErrLimitReached
		}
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
	if _, err := s.col(colWebhooks).InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return api.WebhookRecord{}, api.ErrDuplicate
		}
		return api.WebhookRecord{}, err
	}
	return doc.toAPI(), nil
}

func (s *OpenPlatformStore) ListWebhooks(ctx context.Context, ownerType, ownerID string) ([]api.WebhookRecord, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	cur, err := s.col(colWebhooks).Find(
		ctx,
		bson.M{"ownerType": ownerType, "ownerId": ownerID},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor iteration completed or failed; close failure does not alter decoded webhooks.
		_ = cur.Close(ctx)
	}()
	out := []api.WebhookRecord{}
	for cur.Next(ctx) {
		var row webhookDoc
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, row.toAPI())
	}
	return out, cur.Err()
}

func (s *OpenPlatformStore) GetWebhook(ctx context.Context, webhookID string) (api.WebhookRecord, bool, error) {
	if err := s.requireDB(); err != nil {
		return api.WebhookRecord{}, false, err
	}
	if webhookID == "" {
		return api.WebhookRecord{}, false, nil
	}
	var doc webhookDoc
	err := s.col(colWebhooks).FindOne(ctx, bson.M{"webhookId": webhookID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.WebhookRecord{}, false, nil
	}
	if err != nil {
		return api.WebhookRecord{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *OpenPlatformStore) UpdateWebhook(ctx context.Context, webhookID, ownerType, ownerID string, in api.UpdateWebhookInput) (api.WebhookRecord, error) {
	if err := s.requireDB(); err != nil {
		return api.WebhookRecord{}, err
	}
	set := bson.M{"updatedAt": in.Now}
	if in.Name != nil {
		set["name"] = *in.Name
	}
	if in.TargetURL != nil {
		set["targetUrl"] = *in.TargetURL
	}
	if in.HasEvents {
		set["events"] = slices.Clone(in.Events)
	}
	if in.Enabled != nil {
		set["enabled"] = *in.Enabled
	}
	var doc webhookDoc
	err := s.col(colWebhooks).FindOneAndUpdate(
		ctx,
		bson.M{"webhookId": webhookID, "ownerType": ownerType, "ownerId": ownerID},
		bson.M{"$set": set},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.WebhookRecord{}, api.ErrNotFound
	}
	if err != nil {
		return api.WebhookRecord{}, err
	}
	return doc.toAPI(), nil
}

func (s *OpenPlatformStore) DeleteWebhook(ctx context.Context, webhookID, ownerType, ownerID string) error {
	if err := s.requireDB(); err != nil {
		return err
	}
	res, err := s.col(colWebhooks).DeleteOne(ctx, bson.M{
		"webhookId": webhookID,
		"ownerType": ownerType,
		"ownerId":   ownerID,
	})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return api.ErrNotFound
	}
	_, _ = s.col(colWebhookDeliveries).DeleteMany(ctx, bson.M{"webhookId": webhookID})
	return nil
}

func (s *OpenPlatformStore) CreateDelivery(ctx context.Context, d api.WebhookDelivery) (api.WebhookDelivery, error) {
	if err := s.requireDB(); err != nil {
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
	if _, err := s.col(colWebhookDeliveries).InsertOne(ctx, doc); err != nil {
		return api.WebhookDelivery{}, err
	}
	return doc.toAPI(), nil
}

func (s *OpenPlatformStore) GetDelivery(ctx context.Context, deliveryID string) (api.WebhookDelivery, bool, error) {
	if err := s.requireDB(); err != nil {
		return api.WebhookDelivery{}, false, err
	}
	var doc webhookDeliveryDoc
	err := s.col(colWebhookDeliveries).FindOne(ctx, bson.M{"deliveryId": deliveryID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.WebhookDelivery{}, false, nil
	}
	if err != nil {
		return api.WebhookDelivery{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *OpenPlatformStore) UpdateDeliveryAttempt(ctx context.Context, deliveryID string, status string, attempts int, statusCode int, latencyMs int64, outcomeCode string, nextRetryAt, deliveredAt *int64, now int64) error {
	if err := s.requireDB(); err != nil {
		return err
	}
	set := bson.M{
		"status":      status,
		"attempts":    attempts,
		"statusCode":  statusCode,
		"latencyMs":   latencyMs,
		"outcomeCode": outcomeCode,
		"updatedAt":   now,
	}
	unset := bson.M{}
	if nextRetryAt != nil {
		set["nextRetryAt"] = *nextRetryAt
	} else {
		unset["nextRetryAt"] = ""
	}
	if deliveredAt != nil {
		set["deliveredAt"] = *deliveredAt
	}
	update := bson.M{"$set": set}
	if len(unset) > 0 {
		update["$unset"] = unset
	}
	_, err := s.col(colWebhookDeliveries).UpdateOne(ctx, bson.M{"deliveryId": deliveryID}, update)
	return err
}

func (s *OpenPlatformStore) ListDeliveries(ctx context.Context, webhookID string, limit int) ([]api.WebhookDelivery, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	cur, err := s.col(colWebhookDeliveries).Find(
		ctx,
		bson.M{"webhookId": webhookID},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor iteration completed or failed; close failure does not alter decoded delivery logs.
		_ = cur.Close(ctx)
	}()
	out := []api.WebhookDelivery{}
	for cur.Next(ctx) {
		var row webhookDeliveryDoc
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, row.toAPI())
	}
	return out, cur.Err()
}

// --- Bots ---

func (s *OpenPlatformStore) CreateBot(ctx context.Context, in api.CreateBotInput) (api.BotRecord, error) {
	if err := s.requireDB(); err != nil {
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
	if _, err := s.col(colBots).InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return api.BotRecord{}, api.ErrDuplicate
		}
		return api.BotRecord{}, err
	}
	return doc.toAPI(), nil
}

func (s *OpenPlatformStore) ListBots(ctx context.Context, activeOnly bool) ([]api.BotRecord, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	q := bson.M{}
	if activeOnly {
		q["active"] = true
	}
	cur, err := s.col(colBots).Find(ctx, q, options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor iteration completed or failed; close failure does not alter decoded bots.
		_ = cur.Close(ctx)
	}()
	out := []api.BotRecord{}
	for cur.Next(ctx) {
		var row botDoc
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, row.toAPI())
	}
	return out, cur.Err()
}

func (s *OpenPlatformStore) GetBot(ctx context.Context, botID string) (api.BotRecord, bool, error) {
	if err := s.requireDB(); err != nil {
		return api.BotRecord{}, false, err
	}
	var doc botDoc
	err := s.col(colBots).FindOne(ctx, bson.M{"botId": botID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.BotRecord{}, false, nil
	}
	if err != nil {
		return api.BotRecord{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *OpenPlatformStore) UpdateBot(ctx context.Context, botID string, in api.UpdateBotInput) (api.BotRecord, error) {
	if err := s.requireDB(); err != nil {
		return api.BotRecord{}, err
	}
	set := bson.M{"updatedAt": in.Now}
	if in.Name != nil {
		set["name"] = *in.Name
	}
	if in.Summary != nil {
		set["summary"] = *in.Summary
	}
	if in.CallbackURL != nil {
		set["callbackUrl"] = *in.CallbackURL
	}
	if in.HasCommands {
		set["allowedCommands"] = slices.Clone(in.AllowedCommands)
	}
	if in.Active != nil {
		set["active"] = *in.Active
	}
	var doc botDoc
	err := s.col(colBots).FindOneAndUpdate(
		ctx,
		bson.M{"botId": botID},
		bson.M{"$set": set},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.BotRecord{}, api.ErrNotFound
	}
	if err != nil {
		return api.BotRecord{}, err
	}
	return doc.toAPI(), nil
}

func (s *OpenPlatformStore) DeleteBot(ctx context.Context, botID string) error {
	if err := s.requireDB(); err != nil {
		return err
	}
	res, err := s.col(colBots).DeleteOne(ctx, bson.M{"botId": botID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return api.ErrNotFound
	}
	return nil
}

func (s *OpenPlatformStore) RecordBotInvocation(ctx context.Context, inv api.BotCommandInvocation) (api.BotCommandInvocation, error) {
	if err := s.requireDB(); err != nil {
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
	if _, err := s.col(colBotCommands).InsertOne(ctx, doc); err != nil {
		return api.BotCommandInvocation{}, err
	}
	return doc.toAPI(), nil
}

// --- Syndication Items ---

func (s *OpenPlatformStore) UpsertSyndicationItem(ctx context.Context, rec api.SyndicationRecord) (api.SyndicationRecord, error) {
	if err := s.requireDB(); err != nil {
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
	_, err := s.col(colSyndicationItems).ReplaceOne(
		ctx,
		bson.M{"itemId": doc.ItemID},
		doc,
		options.Replace().SetUpsert(true),
	)
	if err != nil {
		return api.SyndicationRecord{}, err
	}
	return doc.toAPI(), nil
}

func (s *OpenPlatformStore) ListSyndicationItems(ctx context.Context, scope, scopeRef string, limit int) ([]api.SyndicationRecord, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	cur, err := s.col(colSyndicationItems).Find(
		ctx,
		bson.M{"scope": scope, "scopeRef": scopeRef},
		options.Find().SetSort(bson.D{{Key: "publishedAt", Value: -1}}).SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor iteration completed or failed; close failure does not alter decoded syndication items.
		_ = cur.Close(ctx)
	}()
	out := []api.SyndicationRecord{}
	for cur.Next(ctx) {
		var row syndicationItemDoc
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, row.toAPI())
	}
	return out, cur.Err()
}

// --- Export & Cleanup ---

func (s *OpenPlatformStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	if err := s.requireDB(); err != nil {
		return api.ExportBundle{}, err
	}
	hooks, err := s.ListWebhooks(ctx, api.OwnerCreator, accountID)
	if err != nil {
		return api.ExportBundle{}, err
	}
	cur, err := s.col(colBotCommands).Find(
		ctx,
		bson.M{"actorAccountId": accountID},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(500),
	)
	if err != nil {
		return api.ExportBundle{}, err
	}
	defer func() {
		// Cursor iteration completed or failed; close failure does not alter decoded invocations.
		_ = cur.Close(ctx)
	}()
	invs := []api.BotCommandInvocation{}
	for cur.Next(ctx) {
		var row botCommandDoc
		if err := cur.Decode(&row); err != nil {
			return api.ExportBundle{}, err
		}
		invs = append(invs, row.toAPI())
	}
	if err := cur.Err(); err != nil {
		return api.ExportBundle{}, err
	}
	return api.ExportBundle{
		Webhooks:    hooks,
		Invocations: invs,
	}, nil
}

func (s *OpenPlatformStore) CleanupAccountData(ctx context.Context, accountID string) error {
	if err := s.requireDB(); err != nil {
		return err
	}
	hooks, err := s.ListWebhooks(ctx, api.OwnerCreator, accountID)
	if err != nil {
		return err
	}
	for _, h := range hooks {
		_, _ = s.col(colWebhookDeliveries).DeleteMany(ctx, bson.M{"webhookId": h.WebhookID})
	}
	if _, err := s.col(colWebhooks).DeleteMany(ctx, bson.M{"ownerType": api.OwnerCreator, "ownerId": accountID}); err != nil {
		return err
	}
	if _, err := s.col(colBotCommands).DeleteMany(ctx, bson.M{"actorAccountId": accountID}); err != nil {
		return err
	}
	return nil
}
