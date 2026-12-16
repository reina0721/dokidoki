package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
)

type summaryDoc struct {
	UUID    string   `store:"UUID"`
	UID     int64    `store:"uid"`
	Email   string   `store:"email"`
	Roles   []string `store:"roles"`
	Created int64    `store:"userCreateDateTime"`
}

func (d summaryDoc) toSummary() api.AccountSummary {
	return api.AccountSummary{
		AccountID: d.UUID,
		UID:       d.UID,
		Email:     d.Email,
		Roles:     d.Roles,
		CreatedAt: d.Created,
	}
}

var summaryFields = []string{"UUID", "uid", "email", "roles", "userCreateDateTime"}

func (s *Store) ByAccountID(ctx context.Context, accountID string) (api.Credentials, error) {
	if accountID == "" {
		return api.Credentials{}, absentAccount{datastore.ErrNotFound}
	}
	var account document
	err := s.accounts().FindOne(ctx, datastore.Eq("UUID", accountID), datastore.FindOneOptions{}, &account)
	return api.Credentials(account), normalizeMissing(err)
}

type directoryView struct{ store *Store }

func (s *Store) Directory() api.Directory { return directoryView{store: s} }

func (d directoryView) ByAccountID(ctx context.Context, accountID string) (api.AccountSummary, bool, error) {
	if accountID == "" {
		return api.AccountSummary{}, false, nil
	}
	var row summaryDoc
	err := d.store.accounts().FindOne(
		ctx,
		datastore.Eq("UUID", accountID),
		datastore.FindOneOptions{Projection: summaryFields},
		&row,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.AccountSummary{}, false, nil
	}
	if err != nil {
		return api.AccountSummary{}, false, err
	}
	return row.toSummary(), true, nil
}

func (d directoryView) ByUID(ctx context.Context, uid int64) (api.AccountSummary, bool, error) {
	if uid <= 0 {
		return api.AccountSummary{}, false, nil
	}
	var row summaryDoc
	err := d.store.accounts().FindOne(
		ctx,
		datastore.Eq("uid", uid),
		datastore.FindOneOptions{Projection: summaryFields},
		&row,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.AccountSummary{}, false, nil
	}
	if err != nil {
		return api.AccountSummary{}, false, err
	}
	return row.toSummary(), true, nil
}

func (d directoryView) BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]api.AccountSummary, error) {
	out := make(map[string]api.AccountSummary, len(accountIDs))
	if len(accountIDs) == 0 {
		return out, nil
	}
	var rows []summaryDoc
	if err := d.store.accounts().Find(
		ctx,
		datastore.In("UUID", accountIDs),
		datastore.FindOptions{Projection: summaryFields},
		&rows,
	); err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.UUID] = row.toSummary()
	}
	return out, nil
}

func (d directoryView) BatchByUIDs(ctx context.Context, uids []int64) (map[int64]api.AccountSummary, error) {
	out := make(map[int64]api.AccountSummary, len(uids))
	if len(uids) == 0 {
		return out, nil
	}
	var rows []summaryDoc
	if err := d.store.accounts().Find(
		ctx,
		datastore.In("uid", uids),
		datastore.FindOptions{Projection: summaryFields},
		&rows,
	); err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.UID] = row.toSummary()
	}
	return out, nil
}

// FoundingUID returns the account's pre-swap birth UID (originalUid when a vanity SwapUID
// has occurred, otherwise current uid) and whether the public UID was swapped.
func (d directoryView) FoundingUID(ctx context.Context, accountID string) (int64, bool, bool, error) {
	if accountID == "" {
		return 0, false, false, nil
	}
	var row struct {
		UID          int64  `store:"uid"`
		OriginalUID  *int64 `store:"originalUid"`
		UIDSwappedAt *int64 `store:"uidSwappedAt"`
	}
	err := d.store.accounts().FindOne(
		ctx,
		datastore.Eq("UUID", accountID),
		datastore.FindOneOptions{Projection: []string{"uid", "originalUid", "uidSwappedAt"}},
		&row,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return 0, false, false, nil
	}
	if err != nil {
		return 0, false, false, err
	}
	if row.OriginalUID != nil && *row.OriginalUID > 0 {
		return *row.OriginalUID, true, true, nil
	}
	if row.UIDSwappedAt != nil && *row.UIDSwappedAt > 0 {
		return 0, true, true, nil
	}
	return row.UID, false, true, nil
}
