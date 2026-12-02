package indexworker

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexrepair"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readconcern"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

const checkpointCollection = "video-index-repair-inventory"
const pageSize = 64

type Page struct {
	Source        string `json:"source"`
	Examined      int    `json:"examined"`
	Submitted     int    `json:"submitted"`
	Invalid       int    `json:"invalid"`
	Advanced      bool   `json:"advanced"`
	CycleComplete bool   `json:"cycleComplete"`
}

type enroller interface {
	Enroll(context.Context, int64) error
}
type Inventory struct {
	DB   indexrepair.Database
	Work enroller
}

type checkpoint struct {
	Source      int
	After, High float64
	Revision    int64
	AdvancedAt  time.Time `bson:"advancedAt"`
}

type Progress struct {
	Source     string     `json:"source"`
	Revision   int64      `json:"revision"`
	AdvancedAt *time.Time `json:"advancedAt,omitempty"`
}

func sourceName(source int) string {
	return [...]string{"videos", "removed-videos", indexrepair.WorkCollection}[source]
}

func (i Inventory) database() (*mongo.Database, error) {
	active := i.DB.Database()
	if active == nil {
		return nil, errors.New("video index inventory unavailable")
	}
	return active.Client().Database(active.Name(), options.Database().SetReadPreference(readpref.Primary()).SetReadConcern(readconcern.Majority()).SetWriteConcern(writeconcern.Majority())), nil
}

func (i Inventory) Progress(ctx context.Context) (Progress, error) {
	db, err := i.database()
	if err != nil {
		return Progress{}, err
	}
	p, err := loadCheckpoint(ctx, db.Collection(checkpointCollection))
	if err != nil {
		return Progress{}, err
	}
	v := Progress{Source: sourceName(p.Source), Revision: p.Revision}
	if !p.AdvancedAt.IsZero() {
		at := p.AdvancedAt.UTC()
		v.AdvancedAt = &at
	}
	return v, nil
}

func loadCheckpoint(ctx context.Context, coll *mongo.Collection) (checkpoint, error) {
	var p checkpoint
	err := coll.FindOne(ctx, bson.M{"_id": "sweep"}).Decode(&p)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return checkpoint{}, nil
	}
	if err != nil {
		return checkpoint{}, err
	}
	if p.Source < 0 || p.Source > 2 || p.Revision < 1 || !(p.After >= 0 && p.After <= p.High && p.High <= float64(maxID)) {
		return checkpoint{}, errors.New("invalid video index inventory checkpoint")
	}
	return p, nil
}

func numericRange(field string, lo, hi float64) bson.M {
	// Preserve historical int32/int64/whole double KVIDs. Excluding arrays
	// prevents Mongo multikey matching from projecting a non-scalar cursor.
	return bson.M{field: bson.M{"$gt": lo, "$lte": hi}, "$expr": bson.M{"$in": bson.A{
		bson.M{"$type": "$" + field}, bson.A{"int", "long", "double"},
	}}}
}

func key(raw bson.Raw, field string) (float64, error) {
	v := raw.Lookup(field)
	switch v.Type {
	case bson.TypeInt32:
		return float64(v.Int32()), nil
	case bson.TypeInt64:
		return float64(v.Int64()), nil
	case bson.TypeDouble:
		return v.Double(), nil
	default:
		return 0, errors.New("invalid video index inventory cursor")
	}
}

func (i Inventory) Page(ctx context.Context) (Page, error) {
	db, err := i.database()
	if err != nil {
		return Page{}, err
	}
	checkpoints := db.Collection(checkpointCollection)
	p, err := loadCheckpoint(ctx, checkpoints)
	if err != nil {
		return Page{}, err
	}
	source := sourceName(p.Source)
	field := "videoId"
	isLedger := source == indexrepair.WorkCollection
	if isLedger {
		field = "_id"
	}
	result := Page{Source: source}
	coll := db.Collection(source)
	proj := bson.M{field: 1}
	if isLedger {
		proj["state"] = 1
	} else {
		proj["_id"] = 0
	}
	if p.High == 0 {
		raw, err := coll.FindOne(ctx, numericRange(field, 0, float64(maxID)), options.FindOne().SetSort(bson.D{{Key: field, Value: -1}}).SetProjection(proj)).Raw()
		if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
			return result, err
		}
		if err == nil {
			p.High, err = key(raw, field)
			if err != nil {
				return result, err
			}
		}
	}
	if p.High > 0 {
		rows, err := coll.Find(ctx, numericRange(field, p.After, p.High), options.Find().SetSort(bson.D{{Key: field, Value: 1}}).SetProjection(proj).SetLimit(pageSize).SetBatchSize(pageSize))
		if err != nil {
			return result, err
		}
		defer rows.Close(ctx)
		for rows.Next(ctx) {
			value, err := key(rows.Current, field)
			if err != nil {
				return result, err
			}
			result.Examined++
			p.After = value
			if math.Trunc(value) != value {
				result.Invalid++
				continue
			}
			if isLedger {
				state, _ := rows.Current.Lookup("state").StringValueOK()
				if state != "clean" {
					continue
				}
			}
			if err := i.Work.Enroll(ctx, int64(value)); err != nil {
				return result, err
			}
			result.Submitted++
		}
		if err := rows.Err(); err != nil {
			return result, err
		}
	}
	end := result.Examined < pageSize || p.After >= p.High
	if end {
		p.Source = (p.Source + 1) % 3
		p.After = 0
		p.High = 0
	}
	update := bson.M{"$set": bson.M{"source": p.Source, "after": p.After, "high": p.High}, "$inc": bson.M{"revision": int64(1)}, "$currentDate": bson.M{"advancedAt": true}}
	changed, err := checkpoints.UpdateOne(ctx, bson.M{"_id": "sweep", "revision": p.Revision}, update, options.UpdateOne().SetUpsert(p.Revision == 0))
	if mongo.IsDuplicateKeyError(err) {
		return result, nil
	} // concurrent first page won
	if err != nil {
		return result, err
	}
	result.Advanced = changed.MatchedCount+changed.UpsertedCount == 1
	result.CycleComplete = result.Advanced && end && p.Source == 0
	return result, nil
}
