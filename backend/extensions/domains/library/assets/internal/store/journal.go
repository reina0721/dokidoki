package store

import (
	"context"
	"errors"
	"net/url"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

type Store struct{ conn docconn.Connection }

func New(conn docconn.Connection) Store { return Store{conn: conn} }
func (s Store) database() (*mongo.Database, error) {
	db := docconn.Database(s.conn)
	if db == nil {
		return nil, errors.New("asset database unavailable")
	}
	return db, nil
}

const reservations = "media-asset-reservations"
const references = "media-asset-references"

// A grant is usable immediately. Refuse to expose one from an unfinished business transaction.
func (s Store) journal(ctx context.Context) (*mongo.Collection, error) {
	tx := mongo.SessionFromContext(ctx)
	if tx != nil && tx.TransactionRunning() {
		return nil, errors.New("media signing requires its own committed reservation")
	}
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	return db.Collection(reservations, options.Collection().SetWriteConcern(writeconcern.Majority())), nil
}

// writer returns an isolated context and database handle owned exclusively by
// domains.assets so cross-domain callers never share transactions across stores.
func (s Store) writer(ctx context.Context) (context.Context, *mongo.Database, error) {
	db, err := s.database()
	if err != nil {
		return nil, nil, err
	}
	return docconn.Independent(ctx), db, nil
}
func (s Store) Reserve(ctx context.Context, r api.Reservation) error {
	if !r.Valid() {
		return errors.New("invalid media reservation")
	}
	doc := bson.M{"_id": media.Fingerprint(r.ID), "name": r.Name, "owner": r.Owner, "purpose": r.Purpose, "generation": int64(1), "status": "reserved", "createdAt": r.Created.UTC(), "correlation": "planned"}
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
	_, err = col.InsertOne(ctx, doc)
	return err
}
func (s Store) Finish(ctx context.Context, id string, issued bool) error {
	state := "issuing-unknown"
	if issued {
		state = "issued"
	}
	statuses := bson.A{"reserved", state}
	if issued {
		statuses = append(statuses, "issuing-unknown")
	}
	col, err := s.journal(ctx)
	if err != nil {
		return err
	}
	result, err := col.UpdateOne(ctx, bson.M{"_id": media.Fingerprint(id), "status": bson.M{"$in": statuses}, "generation": int64(1)}, bson.M{"$set": bson.M{"status": state}})
	if err == nil && result.MatchedCount != 1 {
		return errors.New("media reservation no longer current")
	}
	return err
}

func (s Store) Attach(ctx context.Context, owner, purpose, entity, slot, name string) error {
	opCtx, db, err := s.writer(ctx)
	if err != nil {
		return err
	}
	if owner == "" || entity == "" || slot == "" || purpose == "" {
		return errors.New("invalid media reference")
	}
	// Hash keys to avoid storing submitted URLs, query credentials or unbounded client strings.
	key := bson.D{{Key: "entity", Value: entity}, {Key: "slot", Value: slot}}
	keyID := media.Fingerprint(name)
	col := db.Collection(references, options.Collection().SetWriteConcern(writeconcern.Majority()))
	if name == "" {
		_, err := col.UpdateOne(opCtx, bson.M{"_id": key}, bson.M{"$set": bson.M{"owner": owner, "purpose": purpose, "source": "default"}, "$unset": bson.M{"asset": "", "generation": ""}}, options.UpdateOne().SetUpsert(true))
		return err
	}
	var record struct {
		Owner, Purpose, Status string
		Generation             int64
	}
	err = db.Collection(reservations).FindOne(opCtx, bson.M{"_id": keyID}).Decode(&record)
	source := "pending"
	switch {
	case errors.Is(err, mongo.ErrNoDocuments):
		source = "historical"
		if u, e := url.Parse(name); e == nil && (u.Scheme == "http" || u.Scheme == "https") {
			source = "external"
		}
	case err != nil:
		return err
	case record.Owner != owner || record.Purpose != purpose:
		return api.ErrOwnershipMismatch
	}
	_, err = col.UpdateOne(opCtx, bson.M{"_id": key}, bson.M{"$set": bson.M{"owner": owner, "purpose": purpose, "asset": keyID, "source": source, "generation": record.Generation}}, options.UpdateOne().SetUpsert(true))
	return err
}

func (s Store) Mark(ctx context.Context, entity, stage string) error {
	opCtx, db, err := s.writer(ctx)
	if err != nil {
		return err
	}
	if entity == "" || stage != "approved" && stage != "archived" {
		return errors.New("invalid media review")
	}
	_, err = db.Collection(references, options.Collection().SetWriteConcern(writeconcern.Majority())).UpdateMany(opCtx, bson.M{"_id.entity": entity}, bson.M{"$set": bson.M{"entityStage": stage}})
	return err
}

func (s Store) Detach(ctx context.Context, owner, purpose, entity, slot string) error {
	opCtx, db, err := s.writer(ctx)
	if err != nil {
		return err
	}
	if owner == "" || purpose == "" || entity == "" || slot == "" {
		return errors.New("invalid media reference")
	}
	_, err = db.Collection(references, options.Collection().SetWriteConcern(writeconcern.Majority())).DeleteOne(opCtx, bson.M{"_id": bson.D{{Key: "entity", Value: entity}, {Key: "slot", Value: slot}}, "owner": owner, "purpose": purpose})
	return err
}
