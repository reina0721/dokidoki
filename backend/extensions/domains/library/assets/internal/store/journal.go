package store

import (
	"context"
	"errors"
	"net/url"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
)

type Store struct{ store datastore.Store }

func New(store datastore.Store) Store { return Store{store: store} }

func (s Store) ds() (datastore.Store, error) {
	if s.store == nil {
		return nil, errors.New("asset database unavailable")
	}
	return s.store, nil
}

const (
	reservations = "media-asset-reservations"
	references   = "media-asset-references"
)

type refKey struct {
	Entity string `store:"entity"`
	Slot   string `store:"slot"`
}

// A grant is usable immediately. Refuse to expose one from an unfinished business transaction.
func (s Store) journal(ctx context.Context) (datastore.Collection, error) {
	if transaction.OwnerFrom(ctx) != "" {
		return nil, errors.New("media signing requires its own committed reservation")
	}
	ds, err := s.ds()
	if err != nil {
		return nil, err
	}
	return ds.Collection(reservations), nil
}

// writer returns an isolated context and datastore handle owned exclusively by
// domains.assets so cross-domain callers never share transactions across stores.
func (s Store) writer(ctx context.Context) (context.Context, datastore.Store, error) {
	ds, err := s.ds()
	if err != nil {
		return nil, nil, err
	}
	return ds.DetachTx(ctx), ds, nil
}

func (s Store) Reserve(ctx context.Context, r api.Reservation) error {
	if !r.Valid() {
		return errors.New("invalid media reservation")
	}
	doc := datastore.Document{
		"_id":         media.Fingerprint(r.ID),
		"name":        r.Name,
		"owner":       r.Owner,
		"purpose":     r.Purpose,
		"generation":  int64(1),
		"status":      "reserved",
		"createdAt":   r.Created.UTC(),
		"correlation": "planned",
	}
	if r.Name == "" {
		doc["correlation"] = "unknown"
	}
	if !r.Expires.IsZero() {
		doc["expiresAt"] = r.Expires.UTC()
	}
	if r.DeclaredBytes != nil {
		doc["declaredBytes"] = *r.DeclaredBytes
	}
	col, err := s.journal(ctx)
	if err != nil {
		return err
	}
	return col.InsertOne(ctx, doc)
}

func (s Store) Finish(ctx context.Context, id string, issued bool) error {
	state := "issuing-unknown"
	if issued {
		state = "issued"
	}
	statuses := []string{"reserved", state}
	if issued {
		statuses = append(statuses, "issuing-unknown")
	}
	col, err := s.journal(ctx)
	if err != nil {
		return err
	}
	result, err := col.UpdateOne(
		ctx,
		datastore.And(
			datastore.Eq("_id", media.Fingerprint(id)),
			datastore.In("status", statuses),
			datastore.Eq("generation", int64(1)),
		),
		datastore.NewMutation().Set("status", state),
		false,
	)
	if err == nil && result.Matched != 1 {
		return errors.New("media reservation no longer current")
	}
	return err
}

func (s Store) Attach(ctx context.Context, owner, purpose, entity, slot, name string) error {
	opCtx, ds, err := s.writer(ctx)
	if err != nil {
		return err
	}
	if owner == "" || entity == "" || slot == "" || purpose == "" {
		return errors.New("invalid media reference")
	}
	// Hash keys to avoid storing submitted URLs, query credentials or unbounded client strings.
	key := refKey{Entity: entity, Slot: slot}
	keyID := media.Fingerprint(name)
	col := ds.Collection(references)
	if name == "" {
		_, err := col.UpdateOne(
			opCtx,
			datastore.Eq("_id", key),
			datastore.NewMutation().
				Set("owner", owner).
				Set("purpose", purpose).
				Set("source", "default").
				Unset("asset").
				Unset("generation"),
			true,
		)
		return err
	}
	var record struct {
		Owner      string `store:"owner"`
		Purpose    string `store:"purpose"`
		Status     string `store:"status"`
		Generation int64  `store:"generation"`
	}
	err = ds.Collection(reservations).FindOne(opCtx, datastore.Eq("_id", keyID), datastore.FindOneOptions{}, &record)
	source := "pending"
	switch {
	case errors.Is(err, datastore.ErrNotFound):
		source = "historical"
		if u, e := url.Parse(name); e == nil && (u.Scheme == "http" || u.Scheme == "https") {
			source = "external"
		}
	case err != nil:
		return err
	case record.Owner != owner || record.Purpose != purpose:
		return api.ErrOwnershipMismatch
	}
	_, err = col.UpdateOne(
		opCtx,
		datastore.Eq("_id", key),
		datastore.NewMutation().
			Set("owner", owner).
			Set("purpose", purpose).
			Set("asset", keyID).
			Set("source", source).
			Set("generation", record.Generation),
		true,
	)
	return err
}

func (s Store) Mark(ctx context.Context, entity, stage string) error {
	opCtx, ds, err := s.writer(ctx)
	if err != nil {
		return err
	}
	if entity == "" || stage != "approved" && stage != "archived" {
		return errors.New("invalid media review")
	}
	_, err = ds.Collection(references).UpdateMany(
		opCtx,
		datastore.Eq("_id.entity", entity),
		datastore.NewMutation().Set("entityStage", stage),
	)
	return err
}

func (s Store) Detach(ctx context.Context, owner, purpose, entity, slot string) error {
	opCtx, ds, err := s.writer(ctx)
	if err != nil {
		return err
	}
	if owner == "" || purpose == "" || entity == "" || slot == "" {
		return errors.New("invalid media reference")
	}
	_, err = ds.Collection(references).DeleteOne(
		opCtx,
		datastore.And(
			datastore.Eq("_id", refKey{Entity: entity, Slot: slot}),
			datastore.Eq("owner", owner),
			datastore.Eq("purpose", purpose),
		),
	)
	return err
}
