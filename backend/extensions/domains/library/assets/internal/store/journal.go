package store

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
)

type Store struct {
	store        datastore.Store
	objects      objectstore.Store
	uploadPolicy func() quota.UploadPolicy
	tier         api.TierResolver
}

func New(store datastore.Store) Store { return Store{store: store} }

func (s Store) WithDirectUploadVerifier(objects objectstore.Store, uploadPolicy func() quota.UploadPolicy, tier api.TierResolver) Store {
	s.objects = objects
	s.uploadPolicy = uploadPolicy
	s.tier = tier
	return s
}

func (s Store) policy() quota.UploadPolicy {
	if s.uploadPolicy != nil {
		return s.uploadPolicy()
	}
	return quota.DefaultUploadPolicy()
}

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

func reservationDoc(r api.Reservation) datastore.Document {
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
	return doc
}

func (s Store) Reserve(ctx context.Context, r api.Reservation) error {
	if !r.Valid() {
		return errors.New("invalid media reservation")
	}
	col, err := s.journal(ctx)
	if err != nil {
		return err
	}
	return col.InsertOne(ctx, reservationDoc(r))
}

func (s Store) ReserveWithinDailyQuota(ctx context.Context, r api.Reservation, owners []string, dailyQuotaBytes int64) error {
	if !r.Valid() {
		return errors.New("invalid media reservation")
	}
	if transaction.OwnerFrom(ctx) != "" {
		return errors.New("media signing requires its own committed reservation")
	}
	if dailyQuotaBytes <= 0 || r.DeclaredBytes == nil || *r.DeclaredBytes <= 0 {
		return s.Reserve(ctx, r)
	}
	requested := *r.DeclaredBytes
	if requested > dailyQuotaBytes {
		return api.NewDailyQuotaError(ctx)
	}
	ds, err := s.ds()
	if err != nil {
		return err
	}
	ownerList := []string{r.Owner}
	for _, alias := range owners {
		trimmed := strings.TrimSpace(alias)
		if trimmed != "" && !slices.Contains(ownerList, trimmed) {
			ownerList = append(ownerList, trimmed)
		}
	}
	createdUTC := r.Created.UTC()
	dayStart := time.Date(createdUTC.Year(), createdUTC.Month(), createdUTC.Day(), 0, 0, 0, 0, time.UTC)
	dayEnd := dayStart.Add(24 * time.Hour)

	var ownerFilter datastore.Filter
	if len(ownerList) == 1 {
		ownerFilter = datastore.Eq("owner", ownerList[0])
	} else {
		ownerFilter = datastore.In("owner", ownerList)
	}
	filter := datastore.And(
		ownerFilter,
		datastore.Eq("purpose", r.Purpose),
		datastore.In("status", []string{"reserved", "issued", "issuing-unknown"}),
		datastore.Gte("createdAt", dayStart),
		datastore.Lt("createdAt", dayEnd),
	)
	doc := reservationDoc(r)
	return ds.WithinTx(ds.DetachTx(ctx), func(txCtx context.Context) error {
		var rows []struct {
			DeclaredBytes *int64 `store:"declaredBytes"`
		}
		if err := ds.Collection(reservations).Find(
			txCtx,
			filter,
			datastore.FindOptions{Projection: []string{"declaredBytes"}},
			&rows,
		); err != nil {
			return err
		}
		var usedToday int64
		for _, row := range rows {
			if row.DeclaredBytes != nil && *row.DeclaredBytes > 0 {
				usedToday += *row.DeclaredBytes
			}
		}
		if usedToday+requested > dailyQuotaBytes {
			return api.NewDailyQuotaError(ctx)
		}
		return ds.Collection(reservations).InsertOne(txCtx, doc)
	})
}

func (s Store) AbortReservation(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return nil
	}
	opCtx, ds, err := s.writer(ctx)
	if err != nil {
		return err
	}
	_, err = ds.Collection(reservations).UpdateOne(
		opCtx,
		datastore.Eq("_id", media.Fingerprint(id)),
		datastore.NewMutation().Set("status", "aborted"),
		false,
	)
	return err
}

func (s Store) LookupReservation(ctx context.Context, id string) (api.Reservation, bool, error) {
	if strings.TrimSpace(id) == "" {
		return api.Reservation{}, false, nil
	}
	opCtx, ds, err := s.writer(ctx)
	if err != nil {
		return api.Reservation{}, false, err
	}
	var doc struct {
		Name          string    `store:"name"`
		Owner         string    `store:"owner"`
		Purpose       string    `store:"purpose"`
		DeclaredBytes *int64    `store:"declaredBytes"`
		CreatedAt     time.Time `store:"createdAt"`
		ExpiresAt     time.Time `store:"expiresAt"`
	}
	err = ds.Collection(reservations).FindOne(opCtx, datastore.Eq("_id", media.Fingerprint(id)), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Reservation{}, false, nil
	}
	if err != nil {
		return api.Reservation{}, false, err
	}
	return api.Reservation{
		ID:            id,
		Name:          doc.Name,
		Owner:         doc.Owner,
		Purpose:       doc.Purpose,
		DeclaredBytes: doc.DeclaredBytes,
		Created:       doc.CreatedAt,
		Expires:       doc.ExpiresAt,
	}, true, nil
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
		Owner         string `store:"owner"`
		Purpose       string `store:"purpose"`
		Status        string `store:"status"`
		Generation    int64  `store:"generation"`
		DeclaredBytes *int64 `store:"declaredBytes"`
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
	case record.Status == "aborted":
		return api.NewFileQuotaError(ctx)
	}
	if s.objects != nil && source != "external" {
		if info, hErr := s.objects.HeadObject(ctx, name); hErr == nil {
			var declaredLimit int64
			if record.DeclaredBytes != nil && *record.DeclaredBytes > 0 {
				declaredLimit = *record.DeclaredBytes
			}
			var tierLimit int64
			tier := s.tier.ResolveOwnerTier(ctx, owner)
			if eff, ok := s.policy().ResolveForTier(purpose, tier); ok && eff.MaxFileBytes > 0 {
				tierLimit = eff.MaxFileBytes
			}
			if (declaredLimit > 0 && info.Size > declaredLimit) || (tierLimit > 0 && info.Size > tierLimit) {
				delCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
				defer cancel()
				_ = s.objects.DeleteObject(delCtx, name) // Best-effort immediate removal of oversized direct-uploaded object.
				if source == "pending" {
					_ = s.AbortReservation(delCtx, name) // Mark reservation aborted so it can never be re-attached.
				}
				return api.NewFileQuotaError(ctx)
			}
		}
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
