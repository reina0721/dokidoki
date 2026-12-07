// Package indexrepair stores video-owned reconciliation state. It never calls Elasticsearch.
package indexrepair

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readconcern"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

const (
	// WorkCollection also supplies tombstones for the inventory reconciliation.
	WorkCollection  = "video-index-repairs"
	fenceCollection = "video-index-fences"
	maxID           = int64(1<<53 - 1)
)

var (
	errUnavailable = errors.New("video index repair store unavailable")
	errID          = errors.New("invalid video index repair identity")
	errFence       = errors.New("video index fence requires the active video transaction")
)

type Database = docconn.Connection
type Settings struct {
	Hold, Lease, Backoff, MaxBackoff time.Duration
	MaxAttempts                      int
}

func Defaults() Settings {
	return Settings{Hold: 30 * time.Second, Lease: 30 * time.Second, Backoff: time.Second, MaxBackoff: time.Minute, MaxAttempts: 8}
}

type Ledger struct {
	source Database
	cfg    Settings
}

func New(db Database, cfg Settings) *Ledger {
	def := Defaults()
	if cfg.Hold == 0 {
		cfg.Hold = def.Hold
	}
	if cfg.Lease == 0 {
		cfg.Lease = def.Lease
	}
	if cfg.Backoff == 0 {
		cfg.Backoff = def.Backoff
	}
	if cfg.MaxBackoff == 0 {
		cfg.MaxBackoff = def.MaxBackoff
	}
	if cfg.MaxAttempts == 0 {
		cfg.MaxAttempts = def.MaxAttempts
	}
	return &Ledger{db, cfg}
}

func (l *Ledger) LeaseDuration() time.Duration { return l.cfg.Lease }
func (l *Ledger) database() (*mongo.Database, error) {
	if l == nil || l.source == nil {
		return nil, errUnavailable
	}
	db := docconn.Database(l.source)
	if db == nil {
		return nil, errUnavailable
	}
	return db.Client().Database(db.Name(), options.Database().SetReadPreference(readpref.Primary()).SetReadConcern(readconcern.Majority()).SetWriteConcern(writeconcern.Majority())), nil
}

func validID(id int64) bool { return id > 0 && id <= maxID }

// NewSessionContext keeps all the caller's deadlines and operation values,
// but forces the driver to use an independent implicit session.
func independent(ctx context.Context) context.Context { return mongo.NewSessionContext(ctx, nil) }

func (l *Ledger) PrepareStorage(ctx context.Context) error {
	db, err := l.database()
	if err != nil {
		return err
	}
	ctx = independent(ctx)
	for _, name := range []string{WorkCollection, fenceCollection} {
		filter := bson.M{"name": name}
		specs, err := db.ListCollectionSpecifications(ctx, filter)
		if err != nil {
			return err
		}
		if len(specs) == 0 {
			// Re-read after a concurrent create; the winner could have supplied different options.
			err := db.CreateCollection(ctx, name)
			if err != nil && !hasCode(err, 48) {
				return err
			}
			specs, err = db.ListCollectionSpecifications(ctx, filter)
			if err != nil {
				return err
			}
		}
		if len(specs) != 1 {
			return errUnavailable
		}
		capped, _ := specs[0].Options.Lookup("capped").BooleanOK()
		if specs[0].Type != "collection" || specs[0].ReadOnly || capped || specs[0].Options.Lookup("timeseries").Type != 0 || specs[0].Options.Lookup("expireAfterSeconds").Type != 0 {
			return errors.New("video index repair requires ordinary durable collections")
		}
		if err := checkRetention(ctx, db.Collection(name)); err != nil {
			return err
		}
	}
	return nil
}

func checkRetention(ctx context.Context, coll *mongo.Collection) error {
	cur, err := coll.Indexes().List(ctx)
	if err != nil {
		return err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		if cur.Current.Lookup("expireAfterSeconds").Type != 0 {
			return errors.New("video index repair collections cannot expire")
		}
	}
	return cur.Err()
}
func hasCode(err error, code int) bool {
	var e mongo.ServerError
	return errors.As(err, &e) && e.HasErrorCode(code)
}

// Prepare is for the worker. The _id key and CAS are sufficient for correctness;
// a deployment can prebuild the due-work index using a separate DDL role.
func (l *Ledger) Prepare(ctx context.Context) error {
	if err := l.PrepareStorage(ctx); err != nil {
		return err
	}
	db, err := l.database()
	if err != nil {
		return err
	}
	_, err = db.Collection(WorkCollection).Indexes().CreateOne(independent(ctx), mongo.IndexModel{Keys: bson.D{{Key: "state", Value: 1}, {Key: "dueAt", Value: 1}, {Key: "_id", Value: 1}}})
	if ctx.Err() == nil && (hasCode(err, 13) || hasCode(err, 85) || hasCode(err, 86)) {
		return nil
	}
	return err
}

// Fence is the sole method that must participate in the caller's transaction.
// The separate collection prevents the intent write from waiting on this fence.
func (l *Ledger) Fence(ctx context.Context, id int64) error {
	if !validID(id) {
		return errID
	}
	db, err := l.database()
	if err != nil {
		return err
	}
	session := mongo.SessionFromContext(ctx)
	if session == nil || session.Client() != db.Client() || !session.TransactionRunning() {
		return errFence
	}
	_, err = db.Collection(fenceCollection).UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$inc": bson.M{"revision": int64(1)}}, options.UpdateOne().SetUpsert(true))
	return err
}

func after(d time.Duration) any {
	if d == 0 {
		return "$$NOW"
	}
	return bson.M{"$add": bson.A{"$$NOW", d.Milliseconds()}}
}

type record struct {
	ID         int64 `bson:"_id"`
	Generation int64
	State      string
	Attempts   int
	Token      bson.ObjectID
}

// Revision and lease times are assigned by the primary, including during a
// multi-host failover. Clean tombstones retain the monotonic generation.
func (l *Ledger) queue(ctx context.Context, id int64, change any, delay time.Duration, late bool) (record, error) {
	if !validID(id) {
		return record{}, errID
	}
	db, err := l.database()
	if err != nil {
		return record{}, err
	}
	queued := bson.M{
		"generation": bson.M{"$add": bson.A{bson.M{"$ifNull": bson.A{"$generation", int64(0)}}, int64(1)}},
		"state":      "waiting", "attempts": 0, "token": bson.NilObjectID, "reason": "",
		"dueAt": after(delay), "waitingSince": "$$NOW", "dirty": false,
	}
	var unchanged any = "$$ROOT"
	if late {
		// An overtaken worker must not reset the retry budget. A newer sync
		// may currently be waiting to confirm: keep its generation and hold,
		// but require a fresh fenced read before it can become clean.
		queued["attempts"] = bson.M{"$cond": bson.A{workStates("running"), "$attempts", 0}}
		queued["dirty"] = true
		unchanged = bson.M{"$cond": bson.A{workStates("waiting"), bson.M{"$mergeObjects": bson.A{"$$ROOT", bson.M{"dirty": true}}}, "$$ROOT"}}
	}
	next := bson.M{"$mergeObjects": bson.A{"$$ROOT", queued}}
	pipeline := bson.A{bson.M{"$replaceWith": bson.M{"$cond": bson.A{change, next, unchanged}}}}
	coll := db.Collection(WorkCollection)
	opts := options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)
	var r record
	err = coll.FindOneAndUpdate(independent(ctx), bson.M{"_id": id}, pipeline, opts).Decode(&r)
	// A concurrent first insert for the same _id may win the upsert race.
	if mongo.IsDuplicateKeyError(err) {
		err = coll.FindOneAndUpdate(independent(ctx), bson.M{"_id": id}, pipeline, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&r)
	}
	return r, err
}

func (l *Ledger) Intent(ctx context.Context, id int64) (int64, error) {
	r, err := l.queue(ctx, id, true, l.cfg.Hold, false)
	return r.Generation, err
}

func workStates(states ...string) bson.M {
	return bson.M{"$in": bson.A{bson.M{"$ifNull": bson.A{"$state", "missing"}}, states}}
}

func (l *Ledger) Enroll(ctx context.Context, id int64) error {
	_, err := l.queue(ctx, id, workStates("missing", "clean"), 0, false)
	return err
}
func (l *Ledger) Recheck(ctx context.Context, id int64) error {
	_, err := l.queue(ctx, id, workStates("missing", "running", "clean"), l.cfg.Hold, true)
	return err
}

func (l *Ledger) transition(ctx context.Context, filter bson.M, update bson.M) (bool, error) {
	db, err := l.database()
	if err != nil {
		return false, err
	}
	res, err := db.Collection(WorkCollection).UpdateOne(independent(ctx), filter, bson.A{bson.M{"$set": update}})
	return err == nil && res.MatchedCount == 1, err
}

func clean() bson.M {
	return bson.M{"state": "clean", "reason": "", "token": bson.NilObjectID, "dueAt": nil, "dirty": false, "finishedAt": "$$NOW"}
}

func (l *Ledger) Confirm(ctx context.Context, id, generation int64) (bool, error) {
	if !validID(id) || generation < 1 {
		return false, errID
	}
	return l.transition(ctx, bson.M{"_id": id, "generation": generation, "state": "waiting", "dirty": bson.M{"$ne": true}}, clean())
}

func (l *Ledger) Replay(ctx context.Context, id int64) (bool, error) {
	if !validID(id) {
		return false, errID
	}
	return l.transition(ctx, bson.M{"_id": id, "state": "manual"}, bson.M{"state": "waiting", "generation": bson.M{"$add": bson.A{"$generation", int64(1)}}, "reason": "", "attempts": 0, "dueAt": "$$NOW", "waitingSince": "$$NOW", "token": bson.NilObjectID})
}
