package store

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/api"
)

// FederationStore implements api.Store on engine-agnostic datastore collections owned by domains.federation.
type FederationStore struct {
	Store  datastore.Store
	Clock  clock.Source
	Random io.Reader
}

func (s *FederationStore) col(name string) datastore.Collection {
	return s.Store.Collection(name)
}

func (s *FederationStore) requireStore() error {
	if s.Store == nil {
		return errors.New("federation datastore unavailable")
	}
	return nil
}

// --- Actors ---

func (s *FederationStore) UpsertActor(ctx context.Context, in api.UpsertActorInput) (api.ActorRecord, error) {
	if err := s.requireStore(); err != nil {
		return api.ActorRecord{}, err
	}
	handleLower := strings.ToLower(strings.TrimSpace(in.Handle))
	mut := datastore.NewMutation().
		Set("uid", in.UID).
		Set("handle", in.Handle).
		Set("handleLower", handleLower).
		Set("displayName", in.DisplayName).
		Set("summary", in.Summary).
		Set("enabled", in.Enabled).
		Set("did", in.DID).
		Set("updatedAt", in.Now).
		SetOnInsert("accountId", in.AccountID).
		SetOnInsert("publicKeyPem", in.PublicKeyPEM).
		SetOnInsert("privateKeyPem", in.PrivateKeyPEM).
		SetOnInsert("createdAt", in.Now)

	var doc actorDoc
	err := s.col(colActors).FindOneAndUpdate(
		ctx,
		datastore.Eq("accountId", in.AccountID),
		mut,
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&doc,
	)
	if err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.ActorRecord{}, api.ErrHandleTaken
		}
		return api.ActorRecord{}, err
	}
	return doc.toAPI(), nil
}

func (s *FederationStore) GetActorByAccount(ctx context.Context, accountID string) (api.ActorRecord, bool, error) {
	if err := s.requireStore(); err != nil {
		return api.ActorRecord{}, false, err
	}
	if accountID == "" {
		return api.ActorRecord{}, false, nil
	}
	var doc actorDoc
	err := s.col(colActors).FindOne(ctx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.ActorRecord{}, false, nil
	}
	if err != nil {
		return api.ActorRecord{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *FederationStore) GetActorByHandle(ctx context.Context, handle string) (api.ActorRecord, bool, error) {
	if err := s.requireStore(); err != nil {
		return api.ActorRecord{}, false, err
	}
	lower := strings.ToLower(strings.TrimSpace(handle))
	if lower == "" {
		return api.ActorRecord{}, false, nil
	}
	var doc actorDoc
	err := s.col(colActors).FindOne(ctx, datastore.Eq("handleLower", lower), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.ActorRecord{}, false, nil
	}
	if err != nil {
		return api.ActorRecord{}, false, err
	}
	return doc.toAPI(), true, nil
}

// --- Followers ---

func (s *FederationStore) UpsertFollower(ctx context.Context, rec api.FollowerRecord) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	lower := strings.ToLower(strings.TrimSpace(rec.LocalHandle))
	mut := datastore.NewMutation().
		Set("localHandle", rec.LocalHandle).
		Set("localHandleLower", lower).
		Set("remoteInboxUrl", rec.RemoteInboxURL).
		Set("remoteDomain", strings.ToLower(rec.RemoteDomain)).
		Set("status", rec.Status).
		Set("updatedAt", rec.UpdatedAt).
		SetOnInsert("remoteActorId", rec.RemoteActorID).
		SetOnInsert("createdAt", rec.CreatedAt)

	_, err := s.col(colFollowers).UpdateOne(
		ctx,
		datastore.And(datastore.Eq("localHandleLower", lower), datastore.Eq("remoteActorId", rec.RemoteActorID)),
		mut,
		true,
	)
	return err
}

func (s *FederationStore) RemoveFollower(ctx context.Context, localHandle, remoteActorID string) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	lower := strings.ToLower(strings.TrimSpace(localHandle))
	_, err := s.col(colFollowers).DeleteOne(ctx, datastore.And(
		datastore.Eq("localHandleLower", lower),
		datastore.Eq("remoteActorId", remoteActorID),
	))
	return err
}

func (s *FederationStore) ListFollowers(ctx context.Context, localHandle string, limit int) ([]api.FollowerRecord, error) {
	if err := s.requireStore(); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	lower := strings.ToLower(strings.TrimSpace(localHandle))
	var rows []followerDoc
	if err := s.col(colFollowers).Find(
		ctx,
		datastore.And(datastore.Eq("localHandleLower", lower), datastore.Eq("status", api.FollowerStatusAccepted)),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt")},
			Limit: int64(limit),
		},
		&rows,
	); err != nil {
		return nil, err
	}
	out := make([]api.FollowerRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, nil
}

func (s *FederationStore) CountFollowers(ctx context.Context, localHandle string) (int64, error) {
	if err := s.requireStore(); err != nil {
		return 0, err
	}
	lower := strings.ToLower(strings.TrimSpace(localHandle))
	return s.col(colFollowers).Count(ctx, datastore.And(
		datastore.Eq("localHandleLower", lower),
		datastore.Eq("status", api.FollowerStatusAccepted),
	))
}

// --- Activities ---

func (s *FederationStore) SaveActivity(ctx context.Context, rec api.ActivityRecord) (bool, error) {
	if err := s.requireStore(); err != nil {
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
	if err := s.col(colActivities).InsertOne(ctx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (s *FederationStore) ListOutboxActivities(ctx context.Context, localHandle string, limit int) ([]api.ActivityRecord, error) {
	if err := s.requireStore(); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	lower := strings.ToLower(strings.TrimSpace(localHandle))
	var rows []activityDoc
	if err := s.col(colActivities).Find(
		ctx,
		datastore.And(datastore.Eq("localHandleLower", lower), datastore.Eq("direction", api.DirectionOutbound)),
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createdAt")},
			Limit: int64(limit),
		},
		&rows,
	); err != nil {
		return nil, err
	}
	out := make([]api.ActivityRecord, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, nil
}

func (s *FederationStore) CountOutboxActivities(ctx context.Context, localHandle string) (int64, error) {
	if err := s.requireStore(); err != nil {
		return 0, err
	}
	lower := strings.ToLower(strings.TrimSpace(localHandle))
	return s.col(colActivities).Count(ctx, datastore.And(
		datastore.Eq("localHandleLower", lower),
		datastore.Eq("direction", api.DirectionOutbound),
	))
}

// --- Domain Policies ---

func (s *FederationStore) ListDomainPolicies(ctx context.Context) ([]api.DomainPolicy, error) {
	if err := s.requireStore(); err != nil {
		return nil, err
	}
	var rows []domainPolicyDoc
	if err := s.col(colDomainPolicies).Find(
		ctx,
		datastore.All(),
		datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("domain")}},
		&rows,
	); err != nil {
		return nil, err
	}
	out := make([]api.DomainPolicy, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toAPI())
	}
	return out, nil
}

func (s *FederationStore) GetDomainPolicy(ctx context.Context, domain string) (api.DomainPolicy, bool, error) {
	if err := s.requireStore(); err != nil {
		return api.DomainPolicy{}, false, err
	}
	d := strings.ToLower(strings.TrimSpace(domain))
	if d == "" {
		return api.DomainPolicy{}, false, nil
	}
	var doc domainPolicyDoc
	err := s.col(colDomainPolicies).FindOne(ctx, datastore.Eq("domain", d), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.DomainPolicy{}, false, nil
	}
	if err != nil {
		return api.DomainPolicy{}, false, err
	}
	return doc.toAPI(), true, nil
}

func (s *FederationStore) UpsertDomainPolicy(ctx context.Context, p api.DomainPolicy) (api.DomainPolicy, error) {
	if err := s.requireStore(); err != nil {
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
	_, err := s.col(colDomainPolicies).ReplaceOne(ctx, datastore.Eq("domain", d), doc, true)
	if err != nil {
		return api.DomainPolicy{}, err
	}
	return doc.toAPI(), nil
}

func (s *FederationStore) DeleteDomainPolicy(ctx context.Context, domain string) error {
	if err := s.requireStore(); err != nil {
		return err
	}
	d := strings.ToLower(strings.TrimSpace(domain))
	deleted, err := s.col(colDomainPolicies).DeleteOne(ctx, datastore.Eq("domain", d))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrNotFound
	}
	return nil
}

// --- Export & Cleanup ---

func (s *FederationStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	if err := s.requireStore(); err != nil {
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
	if err := s.requireStore(); err != nil {
		return err
	}
	actor, found, err := s.GetActorByAccount(ctx, accountID)
	if err != nil {
		return err
	}
	if found {
		lower := strings.ToLower(strings.TrimSpace(actor.Handle))
		_, _ = s.col(colFollowers).DeleteMany(ctx, datastore.Eq("localHandleLower", lower))
		_, _ = s.col(colActivities).DeleteMany(ctx, datastore.Eq("localHandleLower", lower))
	}
	if _, err := s.col(colActors).DeleteOne(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	_, _ = s.col(colActivities).DeleteMany(ctx, datastore.Eq("accountId", accountID))
	return nil
}
