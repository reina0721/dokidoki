package persistence

import (
	"bytes"
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publicdetail"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readconcern"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

// PublicDetails uses one primary snapshot per command. The conditional full read
// matches both identities and revisions in that same snapshot.
type PublicDetails struct {
	Reader
	Boundary interface {
		View(context.Context) (transaction.View, error)
	}
}

// An embedding may issue a read inside its own session or transaction. Its
// causal view and uncommitted writes always belong to the original caller.
func (s PublicDetails) PrivateView(ctx context.Context) (bool, error) {
	if s.Boundary != nil {
		v, err := s.Boundary.View(ctx)
		return v != transaction.Public || mongo.SessionFromContext(ctx) != nil, err
	}
	return mongo.SessionFromContext(ctx) != nil, nil
}

func (s PublicDetails) collection() *mongo.Collection {
	return s.Docs.Documents(s.DB.Database(), "videos", options.Collection().SetReadPreference(readpref.Primary()).SetReadConcern(readconcern.Snapshot()))
}

func (s PublicDetails) Revision(ctx context.Context, id int64) (publicdetail.Version, bool, error) {
	var version publicdetail.Version
	pipeline := bson.A{
		bson.M{"$match": bson.M{"videoId": id, "pendingReview": false}}, bson.M{"$limit": 2},
		bson.M{"$lookup": bson.M{"from": s.Profiles.DetailSource(), "localField": "uploaderUUID", "foreignField": "UUID", "pipeline": bson.A{bson.M{"$limit": 2}, bson.M{"$project": bson.M{"_publicDetailRevision": 1}}}, "as": "authors"}},
		bson.M{"$project": bson.M{"_publicDetailRevision": 1, "authors": 1}},
	}
	cur, err := s.collection().Aggregate(ctx, pipeline)
	if err != nil {
		return version, false, err
	}
	defer cur.Close(ctx)
	if !cur.Next(ctx) {
		return version, false, cur.Err()
	}
	// Decode the two facts from raw BSON: malformed or pre-revision legacy rows
	// must take the historical projection without coercing their field types.
	raw := cur.Current
	videoID, valid := raw.Lookup("_id").ObjectIDOK()
	if !valid {
		return version, false, nil
	}
	videoRev, valid := revisionNumber(raw.Lookup("_publicDetailRevision"))
	if !valid {
		return version, false, nil
	}
	authors, ok := raw.Lookup("authors").ArrayOK()
	if !ok {
		return version, false, nil
	}
	records, err := authors.Values()
	if err != nil || len(records) != 1 {
		return version, false, err
	}
	author, ok := records[0].DocumentOK()
	if !ok {
		return version, false, nil
	}
	authorID, valid := author.Lookup("_id").ObjectIDOK()
	if !valid {
		return version, false, nil
	}
	authorRev, valid := revisionNumber(author.Lookup("_publicDetailRevision"))
	if !valid {
		return version, false, nil
	}
	if cur.Next(ctx) {
		return version, false, nil
	}
	if err := cur.Err(); err != nil {
		return version, false, err
	}
	return publicdetail.Version{Video: videoID.Hex(), Author: authorID.Hex(), VideoRevision: videoRev, AuthorRevision: authorRev}, true, nil
}
func revisionNumber(v bson.RawValue) (int64, bool) {
	if n, ok := v.Int64OK(); ok {
		return n, n > 0
	}
	if n, ok := v.Int32OK(); ok {
		return int64(n), n > 0
	}
	return 0, false
}

func (s PublicDetails) Public(ctx context.Context, id int64, v publicdetail.Version) ([]byte, bool, error) {
	videoID, err := bson.ObjectIDFromHex(v.Video)
	if err != nil {
		return nil, false, err
	}
	authorID, err := bson.ObjectIDFromHex(v.Author)
	if err != nil {
		return nil, false, err
	}
	// Recheck cardinality at materialization. A duplicate inserted after Revision
	// invalidates the proof even when the first record still has the same ID.
	stages := bson.A{
		bson.M{"$match": bson.M{"videoId": id, "pendingReview": false}}, bson.M{"$limit": 2},
		bson.M{"$group": bson.M{"_id": nil, "n": bson.M{"$sum": 1}, "video": bson.M{"$first": "$$ROOT"}}},
		bson.M{"$match": bson.M{"n": 1}}, bson.M{"$replaceWith": "$video"},
		bson.M{"$match": bson.M{"_id": videoID, "_publicDetailRevision": v.VideoRevision}},
		bson.M{"$lookup": bson.M{"from": s.Profiles.DetailSource(), "localField": "uploaderUUID", "foreignField": "UUID", "pipeline": bson.A{bson.M{"$limit": 2}}, "as": "author"}},
		bson.M{"$match": bson.M{"$expr": bson.M{"$eq": bson.A{bson.M{"$size": "$author"}, 1}}}},
		bson.M{"$unwind": "$author"},
		bson.M{"$match": bson.M{"author._id": authorID, "author._publicDetailRevision": v.AuthorRevision}},
	}
	return s.raw(ctx, stages)
}

func (s PublicDetails) raw(ctx context.Context, stages bson.A) ([]byte, bool, error) {
	cur, err := s.collection().Aggregate(ctx, append(stages, bson.M{"$project": detailProjection}, bson.M{"$limit": 1}))
	if err != nil {
		return nil, false, err
	}
	defer cur.Close(ctx)
	if !cur.Next(ctx) {
		return nil, false, cur.Err()
	}
	// The cursor owns Current. Keep precisely the projected BSON bytes before close.
	return bytes.Clone(cur.Current), true, nil
}

func (s PublicDetails) Current(ctx context.Context, id int64) (map[string]any, bool, error) {
	return s.Reader.detailAt(ctx, s.collection(), id)
}
func (PublicDetails) Materialize(raw []byte) (map[string]any, error) {
	decoder := bson.NewDecoder(bson.NewDocumentReader(bytes.NewReader(raw)))
	decoder.DefaultDocumentM()
	var row map[string]any
	if err := decoder.Decode(&row); err != nil {
		return nil, err
	}
	return readDocument(row, false), nil
}
