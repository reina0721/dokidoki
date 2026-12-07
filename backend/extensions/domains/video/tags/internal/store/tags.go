package store

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Settings struct {
	QueryTimeout time.Duration
}

type Tags struct {
	DB       docconn.Connection
	Tx       transaction.Transactor
	Clock    clock.Source
	Observer telemetry.Observer
	Settings Settings
}

type localizedNameDoc struct {
	Locale      string   `bson:"locale"`
	PrimaryName string   `bson:"primaryName"`
	Aliases     []string `bson:"aliases,omitempty"`
}

type tagDoc struct {
	TagID         int64              `bson:"tagId"`
	DefaultLocale string             `bson:"defaultLocale"`
	Names         []localizedNameDoc `bson:"names"`
	CreatedAt     int64              `bson:"createdAt"`
	UpdatedAt     int64              `bson:"updatedAt"`
}

// ProjectDisplay picks the best localized display name according to accepted BCP-47 locales,
// falling back to defaultLocale, then "en", then the first available name.
func ProjectDisplay(names []api.LocalizedName, defaultLocale string, accepted []string) (displayName, displayLocale string) {
	if len(names) == 0 {
		return "", defaultLocale
	}
	byLocale := make(map[string]api.LocalizedName, len(names))
	for _, n := range names {
		byLocale[strings.ToLower(expression.NormalizeLocale(n.Locale))] = n
	}
	for _, cand := range accepted {
		norm := strings.ToLower(expression.NormalizeLocale(cand))
		if n, ok := byLocale[norm]; ok {
			return n.PrimaryName, n.Locale
		}
		if base, _, cut := strings.Cut(norm, "-"); cut {
			if n, ok := byLocale[base]; ok {
				return n.PrimaryName, n.Locale
			}
		}
	}
	if n, ok := byLocale[strings.ToLower(expression.NormalizeLocale(defaultLocale))]; ok {
		return n.PrimaryName, n.Locale
	}
	if n, ok := byLocale["en"]; ok {
		return n.PrimaryName, n.Locale
	}
	return names[0].PrimaryName, names[0].Locale
}

func toAPITag(d tagDoc, accepted []string) api.Tag {
	names := make([]api.LocalizedName, 0, len(d.Names))
	for _, n := range d.Names {
		aliases := n.Aliases
		if aliases == nil {
			aliases = []string{}
		}
		names = append(names, api.LocalizedName{
			Locale:      n.Locale,
			PrimaryName: n.PrimaryName,
			Aliases:     aliases,
		})
	}
	dispName, dispLocale := ProjectDisplay(names, d.DefaultLocale, accepted)
	return api.Tag{
		TagID:         d.TagID,
		DefaultLocale: d.DefaultLocale,
		Names:         names,
		DisplayName:   dispName,
		DisplayLocale: dispLocale,
		CreatedAt:     d.CreatedAt,
		UpdatedAt:     d.UpdatedAt,
	}
}

func (s *Tags) database() (*mongo.Database, error) {
	db := docconn.Database(s.DB)
	if db == nil {
		return nil, errors.New("tags database unavailable")
	}
	return db, nil
}

func nextTagID(ctx context.Context, db *mongo.Database) (int64, error) {
	var last struct {
		ID int64 `bson:"tagId"`
	}
	if err := db.Collection("video-tags").FindOne(ctx, bson.M{}, options.FindOne().SetSort(bson.D{{Key: "tagId", Value: -1}}).SetProjection(bson.M{"tagId": 1})).Decode(&last); err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return 0, err
	}
	inc := bson.M{"$add": bson.A{bson.M{"$max": bson.A{bson.M{"$ifNull": bson.A{"$sequenceValue", 0}}, last.ID}}, 1}}
	var seq struct {
		Val int64 `bson:"sequenceValue"`
	}
	err := db.Collection("sequence-values").FindOneAndUpdate(
		ctx,
		bson.M{"_id": "video-tag"},
		bson.A{bson.M{"$set": bson.M{"sequenceValue": inc}}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&seq)
	return seq.Val, err
}

func (s *Tags) Create(ctx context.Context, in api.CreateInput) (api.Tag, error) {
	db, err := s.database()
	if err != nil {
		return api.Tag{}, err
	}
	var saved tagDoc
	write := func(tx context.Context) error {
		id, err := nextTagID(tx, db)
		if err != nil {
			return err
		}
		docs := make([]localizedNameDoc, 0, len(in.Names))
		for _, n := range in.Names {
			docs = append(docs, localizedNameDoc{Locale: n.Locale, PrimaryName: n.PrimaryName, Aliases: n.Aliases})
		}
		saved = tagDoc{
			TagID:         id,
			DefaultLocale: in.DefaultLocale,
			Names:         docs,
			CreatedAt:     in.Now,
			UpdatedAt:     in.Now,
		}
		_, err = db.Collection("video-tags").InsertOne(tx, saved)
		if mongo.IsDuplicateKeyError(err) {
			return api.ErrDuplicate
		}
		return err
	}
	if s.Tx != nil {
		err = s.Tx.Within(ctx, write)
	} else {
		err = write(ctx)
	}
	if err != nil {
		return api.Tag{}, err
	}
	return toAPITag(saved, nil), nil
}

func (s *Tags) Update(ctx context.Context, in api.UpdateInput) (api.Tag, error) {
	db, err := s.database()
	if err != nil {
		return api.Tag{}, err
	}
	set := bson.M{"updatedAt": in.Now}
	if in.DefaultLocale != nil {
		set["defaultLocale"] = *in.DefaultLocale
	}
	if len(in.Names) > 0 {
		docs := make([]localizedNameDoc, 0, len(in.Names))
		for _, n := range in.Names {
			docs = append(docs, localizedNameDoc{Locale: n.Locale, PrimaryName: n.PrimaryName, Aliases: n.Aliases})
		}
		set["names"] = docs
	}
	var updated tagDoc
	err = db.Collection("video-tags").FindOneAndUpdate(
		ctx,
		bson.M{"tagId": in.TagID},
		bson.M{"$set": set},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Tag{}, api.ErrNotFound
	}
	if mongo.IsDuplicateKeyError(err) {
		return api.Tag{}, api.ErrDuplicate
	}
	if err != nil {
		return api.Tag{}, err
	}
	return toAPITag(updated, nil), nil
}

func (s *Tags) Delete(ctx context.Context, tagID int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	res, err := db.Collection("video-tags").DeleteOne(ctx, bson.M{"tagId": tagID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return api.ErrNotFound
	}
	return nil
}

func (s *Tags) Search(ctx context.Context, q api.SearchQuery) (items []api.Tag, total int64, err error) {
	if s.Observer != nil {
		start := time.Now()
		defer func() { telemetry.RecordQueryWork(ctx, s.Observer, start, err) }()
	}
	if s.Settings.QueryTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.Settings.QueryTimeout)
		defer cancel()
	}
	db, err := s.database()
	if err != nil {
		return nil, 0, err
	}
	col := db.Collection("video-tags")
	filter := bson.M{}
	if len(q.IDs) > 0 {
		filter["tagId"] = bson.M{"$in": q.IDs}
	}
	if term := strings.TrimSpace(q.Query); term != "" {
		esc := regexp.QuoteMeta(term)
		filter["$or"] = bson.A{
			bson.M{"names.primaryName": bson.M{"$regex": esc, "$options": "i"}},
			bson.M{"names.aliases": bson.M{"$regex": esc, "$options": "i"}},
		}
	}
	total, err = col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Tag{}, 0, nil
	}
	skip := int64((q.Page - 1) * q.PageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "tagId", Value: 1}}).
		SetSkip(skip).
		SetLimit(int64(q.PageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var docs []tagDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	items = make([]api.Tag, 0, len(docs))
	for _, d := range docs {
		items = append(items, toAPITag(d, q.AcceptedLocales))
	}
	return items, total, nil
}

func (s *Tags) GetByID(ctx context.Context, tagID int64, acceptedLocales []string) (api.Tag, error) {
	db, err := s.database()
	if err != nil {
		return api.Tag{}, err
	}
	var doc tagDoc
	err = db.Collection("video-tags").FindOne(ctx, bson.M{"tagId": tagID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.Tag{}, api.ErrNotFound
	}
	if err != nil {
		return api.Tag{}, err
	}
	return toAPITag(doc, acceptedLocales), nil
}

func (s *Tags) BatchByIDs(ctx context.Context, tagIDs []int64) (map[int64]api.TagCard, error) {
	if len(tagIDs) == 0 {
		return map[int64]api.TagCard{}, nil
	}
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	cur, err := db.Collection("video-tags").Find(ctx, bson.M{"tagId": bson.M{"$in": tagIDs}})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var docs []tagDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make(map[int64]api.TagCard, len(docs))
	for _, d := range docs {
		t := toAPITag(d, nil)
		out[d.TagID] = api.TagCard{
			TagID:         t.TagID,
			DefaultLocale: t.DefaultLocale,
			DisplayName:   t.DisplayName,
		}
	}
	return out, nil
}

func (s *Tags) BatchTermsByIDs(ctx context.Context, tagIDs []int64) (map[int64][]string, error) {
	if len(tagIDs) == 0 {
		return map[int64][]string{}, nil
	}
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	cur, err := db.Collection("video-tags").Find(ctx, bson.M{"tagId": bson.M{"$in": tagIDs}}, options.Find().SetProjection(bson.M{"_id": 0, "tagId": 1, "names": 1}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var docs []tagDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make(map[int64][]string, len(docs))
	for _, d := range docs {
		seen := make(map[string]struct{})
		terms := make([]string, 0, len(d.Names)*2)
		for _, n := range d.Names {
			if p := strings.TrimSpace(n.PrimaryName); p != "" {
				if _, dup := seen[p]; !dup {
					seen[p] = struct{}{}
					terms = append(terms, p)
				}
			}
			for _, a := range n.Aliases {
				if al := strings.TrimSpace(a); al != "" {
					if _, dup := seen[al]; !dup {
						seen[al] = struct{}{}
						terms = append(terms, al)
					}
				}
			}
		}
		out[d.TagID] = terms
	}
	return out, nil
}
