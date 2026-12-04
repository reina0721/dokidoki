// Package mongostore implements the native checkpoint layout and the historical
// sequence actions used by existing Mongo releases.
package mongostore

import (
	"context"
	"errors"
	"time"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const ledgerName = "maintenance-checkpoints"
const leaseDuration = time.Minute

var errDefinition = port.ErrRepairDefinition
var errRun = errors.New("maintenance database operation failed")

// These tags are the production on-disk format, including null or missing
// pageAfter for generations that predate validation paging.
type document struct {
	ID         string    `bson:"_id"`
	Version    int       `bson:"version"`
	Digest     string    `bson:"digest"`
	Fence      int64     `bson:"fence"`
	Owner      string    `bson:"owner"`
	LeaseUntil time.Time `bson:"leaseUntil"`
	Status     string    `bson:"status"`
	PageAfter  []byte    `bson:"pageAfter"`
	Stage      int       `bson:"stage"`
	Cursor     int64     `bson:"cursor"`
	Checked    int64     `bson:"checked"`
	Pending    int64     `bson:"pending"`
	Changed    int64     `bson:"changed"`
	Invalid    int64     `bson:"invalid"`
}

func (d document) lease() port.Lease {
	return port.Lease{
		ID: d.ID, Version: d.Version, Digest: d.Digest, Fence: d.Fence,
		Owner: d.Owner, LeaseUntil: d.LeaseUntil, Status: d.Status,
		Progress: port.Checkpoint{
			Owner: d.ID, Version: d.Version,
			Token: d.PageAfter, Phase: d.Stage, Cursor: d.Cursor,
			Checked: d.Checked, Pending: d.Pending, Changed: d.Changed, Invalid: d.Invalid,
		},
	}
}

type Joined interface{ RequireJoined(context.Context) error }
type Store struct {
	Database Database
	Boundary Joined
}

func ledger(db *mongo.Database) *mongo.Collection {
	return db.Collection(ledgerName, options.Collection().SetReadPreference(readpref.Primary()))
}

func (s Store) collection() (*mongo.Collection, error) {
	db := s.Database.Database()
	if db == nil {
		return nil, errRun
	}
	return ledger(db), nil
}

func (s Store) Read(ctx context.Context, r port.Repair) (*port.Lease, error) {
	col, err := s.collection()
	if err != nil {
		return nil, err
	}
	var doc document
	err = col.FindOne(ctx, bson.M{"_id": r.ID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	lease := doc.lease()
	if err := lease.Validate(r); err != nil {
		return nil, err
	}
	return &lease, nil
}

func deadline() bson.M { return bson.M{"$add": bson.A{"$$NOW", leaseDuration.Milliseconds()}} }

func patch(m bson.M) mongo.Pipeline { return mongo.Pipeline{{{Key: "$set", Value: m}}} }

func progressValues(p port.Checkpoint) bson.M {
	return bson.M{"pageAfter": p.Token, "stage": p.Phase, "cursor": p.Cursor, "checked": p.Checked, "pending": p.Pending, "changed": p.Changed, "invalid": p.Invalid}
}

func (s Store) Claim(ctx context.Context, r port.Repair, owner string) (port.Lease, error) {
	if err := s.Boundary.RequireJoined(ctx); err != nil {
		return port.Lease{}, err
	}
	col, err := s.collection()
	if err != nil {
		return port.Lease{}, err
	}
	prev, err := s.Read(ctx, r)
	if err != nil {
		return port.Lease{}, err
	}
	fence := int64(1)
	p := port.Checkpoint{Owner: r.ID, Version: r.Version}
	filter := bson.M{"_id": r.ID, "owner": owner}
	if prev == nil {
		_, err = col.InsertOne(ctx, document{ID: r.ID, Version: r.Version, Digest: r.Definition, Fence: fence, Owner: owner, Status: "running", LeaseUntil: time.UnixMilli(1)})
		if err != nil {
			return port.Lease{}, err
		}
	} else {
		fence = prev.Fence + 1
		filter["owner"], filter["fence"], filter["digest"], filter["version"], filter["status"] = prev.Owner, prev.Fence, prev.Digest, prev.Version, prev.Status
		if prev.Status == "running" {
			filter["$expr"] = bson.M{"$lte": bson.A{"$leaseUntil", "$$NOW"}}
			if prev.Version == r.Version {
				p = prev.Progress
			}
		}
	}
	set := progressValues(p)
	set["owner"], set["version"], set["digest"], set["fence"], set["status"], set["leaseUntil"] = owner, r.Version, r.Definition, fence, "running", deadline()
	var doc document
	err = col.FindOneAndUpdate(ctx, filter, patch(set), options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return port.Lease{}, port.ErrBusy
	}
	if err != nil {
		return port.Lease{}, err
	}
	lease := doc.lease()
	if err := lease.Validate(r); err != nil {
		return port.Lease{}, err
	}
	return lease, nil
}

func ownership(l port.Lease) bson.M {
	return bson.M{"_id": l.ID, "owner": l.Owner, "fence": l.Fence, "version": l.Version, "digest": l.Digest, "status": "running"}
}

func (s Store) Advance(ctx context.Context, l port.Lease, page port.Page) error {
	if err := s.Boundary.RequireJoined(ctx); err != nil {
		return err
	}
	col, err := s.collection()
	if err != nil {
		return err
	}
	p, done, err := page(ctx)
	if err != nil {
		return err
	}
	guard := ownership(l)
	for field, value := range progressValues(l.Progress) {
		guard[field] = value
	}
	guard["$expr"] = bson.M{"$gt": bson.A{"$leaseUntil", "$$NOW"}}
	set := progressValues(p)
	set["leaseUntil"] = deadline()
	if done {
		set["status"] = "complete"
		set["leaseUntil"] = "$$NOW"
	}
	res, err := col.UpdateOne(ctx, guard, patch(set))
	if err != nil {
		return err
	}
	if res.MatchedCount != 1 {
		return port.ErrLost
	}
	return nil
}

func (s Store) Release(ctx context.Context, l port.Lease) error {
	col, err := s.collection()
	if err != nil {
		return err
	}
	_, err = col.UpdateOne(ctx, ownership(l), patch(bson.M{"leaseUntil": "$$NOW"}))
	return err
}
