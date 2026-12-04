package persistence

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func indexSource(raw bson.Raw) api.IndexSource {
	// The existing index stored embedded objects using the document-map codec.
	decoder := bson.NewDecoder(bson.NewDocumentReader(bytes.NewReader(raw)))
	decoder.DefaultDocumentM()
	var row bson.M
	if err := decoder.Decode(&row); err != nil {
		return api.IndexSource{EncodingError: err}
	}
	var s api.IndexSource
	for _, f := range []struct {
		key  string
		dest *json.RawMessage
	}{{"title", &s.Title}, {"description", &s.Description}, {"videoCategory", &s.Category}, {"videoTagList", &s.Tags}} {
		if v, ok := row[f.key]; ok {
			data, err := json.Marshal(v)
			if err != nil {
				s.EncodingError = err
				break
			}
			*f.dest = data
		}
	}
	return s
}
func (w Writer) moderationRow(ctx context.Context, id int64, publicOnly bool) (bson.Raw, error) {
	filter := bson.M{"videoId": id}
	if publicOnly {
		filter["pendingReview"] = false
	}
	raw, err := w.DB.Database().Collection("videos").FindOne(ctx, filter).Raw()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, api.ErrNotFound
	}
	return raw, err
}
func reviewProof(raw bson.Raw) (api.ReviewProof, error) {
	// Hash the typed identity so historical numeric, string and document keys retain
	// their distinct identities without moving a storage type through the domain.
	key, err := raw.LookupErr("_id")
	if err != nil {
		return api.ReviewProof{}, err
	}
	h := sha256.New()
	h.Write([]byte{byte(key.Type)})
	h.Write(key.Value)
	proof := api.ReviewProof{Identity: hex.EncodeToString(h.Sum(nil))}
	if rev := raw.Lookup("_publicDetailRevision"); rev.Type != 0 {
		if n, ok := rev.AsInt64OK(); ok {
			proof.Revision = n
		} else {
			return proof, errors.New("invalid video revision")
		}
	}
	pending, valid := raw.Lookup("pendingReview").BooleanOK()
	proof.Published = valid && !pending
	proof.Uploader, _ = raw.Lookup("uploaderUUID").StringValueOK()
	proof.Source = indexSource(raw)
	return proof, nil
}
func (w Writer) ReadForModeration(ctx context.Context, id int64, change api.Change) (api.ReviewProof, error) {
	raw, err := w.moderationRow(ctx, id, change == api.Remove)
	if err != nil {
		return api.ReviewProof{}, err
	}
	return reviewProof(raw)
}
func (w Writer) ReadAuthoritative(ctx context.Context, id int64) (api.IndexSource, bool, error) {
	row, err := w.moderationRow(ctx, id, true)
	if errors.Is(err, api.ErrNotFound) {
		return api.IndexSource{}, false, nil
	}
	if err != nil {
		return api.IndexSource{}, false, err
	}
	source := indexSource(row)
	return source, true, source.EncodingError
}
func (w Writer) FinalizeReview(ctx context.Context, id int64, expected api.ReviewProof, change api.Change, uid int64, actor string, now time.Time) (bool, error) {
	raw, err := w.moderationRow(ctx, id, change == api.Remove)
	if err != nil {
		return false, err
	}
	present, err := reviewProof(raw)
	if err != nil {
		return false, err
	}
	// Legacy writers can change indexable fields without incrementing a revision.
	if present.Identity != expected.Identity || present.Revision != expected.Revision || present.Published != expected.Published || present.Uploader != expected.Uploader ||
		!bytes.Equal(present.Source.Title, expected.Source.Title) || !bytes.Equal(present.Source.Description, expected.Source.Description) || !bytes.Equal(present.Source.Category, expected.Source.Category) || !bytes.Equal(present.Source.Tags, expected.Source.Tags) {
		return false, transaction.ErrConflict
	}
	if change == api.Approve && present.Source.EncodingError != nil {
		return false, present.Source.EncodingError
	}
	live := w.DB.Database().Collection("videos")
	match := bson.M{"_id": raw.Lookup("_id"), "videoId": id}
	if change == api.Approve {
		res, err := live.UpdateOne(ctx, match, bson.M{"$set": bson.M{"pendingReview": false}, "$inc": bson.M{"_publicDetailRevision": int64(1)}})
		if err != nil {
			return false, err
		}
		if res.MatchedCount != 1 {
			return false, transaction.ErrConflict
		}
		return !expected.Published, nil
	}
	if change != api.Remove {
		return false, errors.New("invalid moderation action")
	}
	// Copy native values directly. Historic nested documents, document IDs
	// and binary subtypes retain their original encoding through archival.
	elements, err := raw.Elements()
	if err != nil {
		return false, err
	}
	row := make(bson.D, 0, len(elements)+3)
	for _, e := range elements {
		switch e.Key() {
		case "_operatorUid_", "_operatorUUID_", "editDateTime":
			continue
		}
		row = append(row, bson.E{Key: e.Key(), Value: e.Value()})
	}
	row = append(row, bson.E{Key: "_operatorUid_", Value: uid}, bson.E{Key: "_operatorUUID_", Value: actor}, bson.E{Key: "editDateTime", Value: now.UnixMilli()})
	if _, err = w.DB.Database().Collection("removed-videos").InsertOne(ctx, row); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return false, api.ErrArchive
		}
		return false, err
	}
	result, err := live.DeleteOne(ctx, match)
	if err != nil {
		return false, err
	}
	if result.DeletedCount != 1 {
		return false, transaction.ErrConflict
	}
	return true, nil
}
