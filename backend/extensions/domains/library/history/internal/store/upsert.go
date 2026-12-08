package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
)

type Writer struct{ store datastore.Store }

func NewWriter(store datastore.Store) Writer { return Writer{store: store} }

type historyDoc struct {
	AccountID  string `store:"accountId"`
	UID        int64  `store:"uid"`
	TargetType string `store:"targetType"`
	TargetID   string `store:"targetId"`
	Anchor     string `store:"anchor,omitempty"`
	Title      string `store:"title,omitempty"`
	UpdatedAt  int64  `store:"updatedAt"`
}

func toAPIEntry(d historyDoc) api.Entry {
	return api.Entry{
		AccountID:  d.AccountID,
		UID:        d.UID,
		TargetType: d.TargetType,
		TargetID:   d.TargetID,
		Anchor:     d.Anchor,
		Title:      d.Title,
		UpdatedAt:  d.UpdatedAt,
	}
}

func collection(ds datastore.Store, name string) (datastore.Collection, error) {
	if ds == nil {
		return nil, errors.New("history datastore unavailable")
	}
	return ds.Collection(name), nil
}

// Upsert records or refreshes a browsing history entry without clobbering existing
// anchor or title fields when omitted (nil).
func (w Writer) Upsert(ctx context.Context, in api.UpsertInput) (api.Entry, error) {
	coll, err := collection(w.store, "browsing-histories")
	if err != nil {
		return api.Entry{}, err
	}
	match := datastore.And(
		datastore.Eq("accountId", in.AccountID),
		datastore.Eq("targetType", in.TargetType),
		datastore.Eq("targetId", in.TargetID),
	)
	setMut := datastore.NewMutation().
		Set("uid", in.UID).
		Set("updatedAt", in.Now)
	if in.Anchor != nil {
		setMut = setMut.Set("anchor", *in.Anchor)
	}
	if in.Title != nil {
		setMut = setMut.Set("title", *in.Title)
	}
	upsertMut := setMut.
		SetOnInsert("accountId", in.AccountID).
		SetOnInsert("targetType", in.TargetType).
		SetOnInsert("targetId", in.TargetID).
		SetOnInsert("createdAt", in.Now)

	var doc historyDoc
	err = coll.FindOneAndUpdate(ctx, match, upsertMut, datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true}, &doc)
	if errors.Is(err, datastore.ErrDuplicateKey) {
		err = coll.FindOneAndUpdate(ctx, match, setMut, datastore.FindOneAndUpdateOptions{ReturnAfter: true}, &doc)
	}
	if err != nil {
		return api.Entry{}, err
	}
	return toAPIEntry(doc), nil
}

func (w Writer) DeleteEntry(ctx context.Context, accountID, targetType, targetID string) error {
	coll, err := collection(w.store, "browsing-histories")
	if err != nil {
		return err
	}
	_, err = coll.DeleteOne(ctx, datastore.And(
		datastore.Eq("accountId", accountID),
		datastore.Eq("targetType", targetType),
		datastore.Eq("targetId", targetID),
	))
	return err
}

func (w Writer) ClearAll(ctx context.Context, accountID string) error {
	coll, err := collection(w.store, "browsing-histories")
	if err != nil {
		return err
	}
	_, err = coll.DeleteMany(ctx, datastore.Eq("accountId", accountID))
	return err
}
