package store

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

// FederationStore implements api.Store on MongoDB collections owned by domains.federation.
type FederationStore struct {
	DB     docconn.Connection
	Tx     transaction.Transactor
	Clock  clock.Source
	Random io.Reader
}

func (s *FederationStore) col(name string) *mongo.Collection {
	return docconn.Database(s.DB).Collection(name, options.Collection().SetReadPreference(readpref.Primary()))
}

func (s *FederationStore) requireDB() error {
	if s.DB == nil {
		return errors.New("federation store database unavailable")
	}
	return nil
}

// --- Actors ---

func (s *FederationStore) UpsertActor(ctx context.Context, in api.UpsertActorInput) (api.ActorRecord, error) {
	if err := s.requireDB(); err != nil {
		return api.ActorRecord{}, err
	}
	handleLower := strings.ToLower(strings.TrimSpace(in.Handle))
	var doc actorDoc
	err := s.col(colActors).FindOneAndUpdate(
		ctx,
		bson.M{"accountId": in.AccountID},
		bson.M{
			"$set": bson.M{
				"uid":         in.UID,
				"handle":      in.Handle,
				"handleLower": handleLower,
				"displayName": in.DisplayName,
				"summary":     in.Summary,
				"enabled":     in.Enabled,
				"did":         in.DID,
				"updatedAt":   in.Now,
			},
			"$setOnInsert": bson.M{
				"accountId":     in.AccountID,
				"publicKeyPem":  in.PublicKeyPEM,
				"privateKeyPem": in.PrivateKeyPEM,
				"createdAt":     in.Now,
			},
		},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&doc)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return api.ActorRecord{}, api.ErrHandleTaken
		}
		return api.ActorRecord{}, err
	}
	return doc.toAPI(), nil
}

func (s *FederationStore) GetActorByAccount(ctx context.Context, accountID string) (api.ActorRecord, bool, error) {
	if err := s.requireDB(); err != nil {
		return api.ActorRecord{}, false, err
	}
	if accountID == "" {
		return api.ActorRecord{}, false, nil
	}
	var doc actorDoc
	err := s.col(colActors).FindOne(ctx, bson.M{"accountId": accountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.ActorRecord{}, false, nil
	}
	if err != nil {
		return api.ActorRecord{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *FederationStore) GetActorByHandle(ctx context.Context, handle string) (api.ActorRecord, bool, error) {
	if err := s.requireDB(); err != nil {
		return api.ActorRecord{}, false, err
	}
	lower := strings.ToLower(strings.TrimSpace(handle))
	if lower == "" {
		return api.ActorRecord{}, false, nil
	}
	var doc actorDoc
	err := s.col(colActors).FindOne(ctx, bson.M{"handleLower": lower}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.ActorRecord{}, false, nil
	}
	if err != nil {
		return api.ActorRecord{}, false, err
	}
	return doc.toAPI(), true, nil
}

// --- Followers ---

func (s *FederationStore) UpsertFollower(ctx context.Context, rec api.FollowerRecord) error {
	if err := s.requireDB(); err != nil {
		return err
	}
	lower := strings.ToLower(strings.TrimSpace(rec.LocalHandle))
	_, err := s.col(colFollowers).UpdateOne(
		ctx,
		bson.M{"localHandleLower": lower, "remoteActorId": rec.RemoteActorID},
		bson.M{
			"$set": bson.M{
				"localHandle":      rec.LocalHandle,
				"localHandleLower": lower,
				"remoteInboxUrl":   rec.RemoteInboxURL,
				"remoteDomain":     strings.ToLower(rec.RemoteDomain),
				"status":           rec.Status,
				"updatedAt":        rec.UpdatedAt,
			},
			"$setOnInsert": bson.M{
				"remoteActorId": rec.RemoteActorID,
				"createdAt":     rec.CreatedAt,
			},
		},
		options.UpdateOne().SetUpsert(true),
	)
	return err
}

func (s *FederationStore) RemoveFollower(ctx context.Context, localHandle, remoteActorID string) error {
	if err := s.requireDB(); err != nil {
		return err
	}
	lower := strings.ToLower(strings.TrimSpace(localHandle))
	_, err := s.col(colFollowers).DeleteOne(ctx, bson.M{
		"localHandleLower": lower,
		"remoteActorId":    remoteActorID,
	})
	return err
}

func (s *FederationStore) ListFollowers(ctx context.Context, localHandle string, limit int) ([]api.FollowerRecord, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	lower := strings.ToLower(strings.TrimSpace(localHandle))
	cur, err := s.col(colFollowers).Find(
		ctx,
		bson.M{"localHandleLower": lower, "status": api.FollowerStatusAccepted},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor iteration completed or failed; close error does not alter decoded followers.
		_ = cur.Close(ctx)
	}()
	out := []api.FollowerRecord{}
	for cur.Next(ctx) {
		var row followerDoc
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, row.toAPI())
	}
	return out, cur.Err()
}

func (s *FederationStore) CountFollowers(ctx context.Context, localHandle string) (int64, error) {
	if err := s.requireDB(); err != nil {
		return 0, err
	}
	lower := strings.ToLower(strings.TrimSpace(localHandle))
	return s.col(colFollowers).CountDocuments(ctx, bson.M{"localHandleLower": lower, "status": api.FollowerStatusAccepted})
}

// --- Activities ---

func (s *FederationStore) SaveActivity(ctx context.Context, rec api.ActivityRecord) (bool, error) {
	if err := s.requireDB(); err != nil {
		return false, err
	}
	doc := activityDoc{
		ActivityID:       rec.ActivityID,
		LocalHandle:      rec.LocalHandle,
		LocalHandleLower: strings.ToLower(strings.TrimSpace(rec.LocalHandle)),
		AccountID:        rec.AccountID,
		Direction:        rec.Direction,
		ActivityType:     rec.ActivityType,
		ActorURI:         rec.ActorURI,
		ObjectID:         rec.ObjectID,
		RemoteDomain:     strings.ToLower(rec.RemoteDomain),
		Content:          rec.Content,
		Summary:          rec.Summary,
		InReplyTo:        rec.InReplyTo,
		RawPayload:       slices.Clone(rec.RawPayload),
		DeliveryStatus:   rec.DeliveryStatus,
		CreatedAt:        rec.CreatedAt,
	}
	_, err := s.col(colActivities).InsertOne(ctx, doc)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (s *FederationStore) ListOutboxActivities(ctx context.Context, localHandle string, limit int) ([]api.ActivityRecord, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	lower := strings.ToLower(strings.TrimSpace(localHandle))
	cur, err := s.col(colActivities).Find(
		ctx,
		bson.M{"localHandleLower": lower, "direction": api.DirectionOutbound},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor iteration completed or failed; close error does not alter decoded activities.
		_ = cur.Close(ctx)
	}()
	out := []api.ActivityRecord{}
	for cur.Next(ctx) {
		var row activityDoc
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, row.toAPI())
	}
	return out, cur.Err()
}

func (s *FederationStore) CountOutboxActivities(ctx context.Context, localHandle string) (int64, error) {
	if err := s.requireDB(); err != nil {
		return 0, err
	}
	lower := strings.ToLower(strings.TrimSpace(localHandle))
	return s.col(colActivities).CountDocuments(ctx, bson.M{"localHandleLower": lower, "direction": api.DirectionOutbound})
}

// --- Domain Policies ---

func (s *FederationStore) ListDomainPolicies(ctx context.Context) ([]api.DomainPolicy, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	cur, err := s.col(colDomainPolicies).Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "domain", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer func() {
		// Cursor iteration completed or failed; close error does not alter decoded policies.
		_ = cur.Close(ctx)
	}()
	out := []api.DomainPolicy{}
	for cur.Next(ctx) {
		var row domainPolicyDoc
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		out = append(out, row.toAPI())
	}
	return out, cur.Err()
}

func (s *FederationStore) GetDomainPolicy(ctx context.Context, domain string) (api.DomainPolicy, bool, error) {
	if err := s.requireDB(); err != nil {
		return api.DomainPolicy{}, false, err
	}
	d := strings.ToLower(strings.TrimSpace(domain))
	if d == "" {
		return api.DomainPolicy{}, false, nil
	}
	var doc domainPolicyDoc
	err := s.col(colDomainPolicies).FindOne(ctx, bson.M{"domain": d}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.DomainPolicy{}, false, nil
	}
	if err != nil {
		return api.DomainPolicy{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *FederationStore) UpsertDomainPolicy(ctx context.Context, p api.DomainPolicy) (api.DomainPolicy, error) {
	if err := s.requireDB(); err != nil {
		return api.DomainPolicy{}, err
	}
	d := strings.ToLower(strings.TrimSpace(p.Domain))
	doc := domainPolicyDoc{
		Domain:    d,
		Action:    p.Action,
		Reason:    p.Reason,
		UpdatedBy: p.UpdatedBy,
		UpdatedAt: p.UpdatedAt,
	}
	_, err := s.col(colDomainPolicies).ReplaceOne(ctx, bson.M{"domain": d}, doc, options.Replace().SetUpsert(true))
	if err != nil {
		return api.DomainPolicy{}, err
	}
	return doc.toAPI(), nil
}

func (s *FederationStore) DeleteDomainPolicy(ctx context.Context, domain string) error {
	if err := s.requireDB(); err != nil {
		return err
	}
	d := strings.ToLower(strings.TrimSpace(domain))
	res, err := s.col(colDomainPolicies).DeleteOne(ctx, bson.M{"domain": d})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return api.ErrNotFound
	}
	return nil
}

// --- Export & Cleanup ---

func (s *FederationStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	if err := s.requireDB(); err != nil {
		return api.ExportBundle{}, err
	}
	actor, found, err := s.GetActorByAccount(ctx, accountID)
	if err != nil {
		return api.ExportBundle{}, err
	}
	if !found {
		return api.ExportBundle{}, nil
	}
	actor.PrivateKeyPEM = ""
	followers, err := s.ListFollowers(ctx, actor.Handle, 500)
	if err != nil {
		return api.ExportBundle{}, err
	}
	activities, err := s.ListOutboxActivities(ctx, actor.Handle, 100)
	if err != nil {
		return api.ExportBundle{}, err
	}
	return api.ExportBundle{
		Actor:      &actor,
		Followers:  followers,
		Activities: activities,
	}, nil
}

func (s *FederationStore) CleanupAccountData(ctx context.Context, accountID string) error {
	if err := s.requireDB(); err != nil {
		return err
	}
	actor, found, err := s.GetActorByAccount(ctx, accountID)
	if err != nil {
		return err
	}
	if found {
		lower := strings.ToLower(strings.TrimSpace(actor.Handle))
		_, _ = s.col(colFollowers).DeleteMany(ctx, bson.M{"localHandleLower": lower})
		_, _ = s.col(colActivities).DeleteMany(ctx, bson.M{"localHandleLower": lower})
	}
	if _, err := s.col(colActors).DeleteOne(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	_, _ = s.col(colActivities).DeleteMany(ctx, bson.M{"accountId": accountID})
	return nil
}
