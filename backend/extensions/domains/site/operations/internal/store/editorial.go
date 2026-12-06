package store

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type editorialDocRecord struct {
	ID           string `bson:"id"`
	DocType      string `bson:"docType"`
	Slug         string `bson:"slug"`
	Category     string `bson:"category"`
	VersionTag   string `bson:"versionTag"`
	Title        string `bson:"title"`
	Summary      string `bson:"summary"`
	BodyMarkdown string `bson:"bodyMarkdown"`
	Pinned       bool   `bson:"pinned"`
	Published    bool   `bson:"published"`
	PublishedAt  int64  `bson:"publishedAt"`
	Locale       string `bson:"locale"`
	CreatedAt    int64  `bson:"createdAt"`
	UpdatedAt    int64  `bson:"updatedAt"`
	UpdatedBy    string `bson:"updatedBy"`
}

func toEditorialDocModel(d editorialDocRecord) api.EditorialDoc {
	return api.EditorialDoc{
		ID:           d.ID,
		DocType:      d.DocType,
		Slug:         d.Slug,
		Category:     d.Category,
		VersionTag:   d.VersionTag,
		Title:        d.Title,
		Summary:      d.Summary,
		BodyMarkdown: d.BodyMarkdown,
		Pinned:       d.Pinned,
		Published:    d.Published,
		PublishedAt:  d.PublishedAt,
		Locale:       d.Locale,
		CreatedAt:    d.CreatedAt,
		UpdatedAt:    d.UpdatedAt,
		UpdatedBy:    d.UpdatedBy,
	}
}

func validateEditorialDoc(d api.EditorialDoc) error {
	if !api.ValidDocType(d.DocType) {
		return api.ErrInvalidInput
	}
	if d.DocType == api.DocTypeHelpDoc {
		if !api.ValidSlug(d.Slug) {
			return api.ErrInvalidInput
		}
	} else if d.Slug != "" && !api.ValidSlug(d.Slug) {
		return api.ErrInvalidInput
	}
	if len(d.Category) > api.MaxCategoryLen || len(d.VersionTag) > api.MaxVersionTagLen || len(d.Locale) > api.MaxLocaleLen {
		return api.ErrInvalidInput
	}
	if d.Title == "" || utf8.RuneCountInString(d.Title) > api.MaxTitleRunes {
		return api.ErrInvalidInput
	}
	if utf8.RuneCountInString(d.Summary) > api.MaxSummaryRunes {
		return api.ErrInvalidInput
	}
	if d.BodyMarkdown == "" || utf8.RuneCountInString(d.BodyMarkdown) > api.MaxMarkdownRunes {
		return api.ErrInvalidInput
	}
	return nil
}

func (s *OperationsStore) ListEditorialDocs(ctx context.Context, q api.ListEditorialDocsQuery) ([]api.EditorialDoc, int64, error) {
	var col *mongo.Collection
	var err error
	if q.PublishedOnly {
		col, err = s.colRead(colEditorialDocs)
	} else {
		col, err = s.colPrimary(colEditorialDocs)
	}
	if err != nil {
		return nil, 0, err
	}

	filter := bson.M{}
	if dt := strings.TrimSpace(q.DocType); dt != "" {
		filter["docType"] = dt
	}
	if cat := strings.TrimSpace(q.Category); cat != "" {
		filter["category"] = cat
	}
	if q.PublishedOnly {
		filter["published"] = true
	} else if q.Published != nil {
		filter["published"] = *q.Published
	}
	if loc := strings.TrimSpace(q.Locale); loc != "" {
		if q.PublishedOnly {
			filter["locale"] = bson.M{"$in": bson.A{loc, ""}}
		} else {
			filter["locale"] = loc
		}
	}
	if search := strings.TrimSpace(q.Query); search != "" {
		pat := bson.Regex{Pattern: regexp.QuoteMeta(search), Options: "i"}
		filter["$or"] = bson.A{
			bson.M{"title": pat},
			bson.M{"summary": pat},
			bson.M{"bodyMarkdown": pat},
		}
	}

	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePagination(q.Page, q.PageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{
			{Key: "pinned", Value: -1},
			{Key: "publishedAt", Value: -1},
			{Key: "updatedAt", Value: -1},
			{Key: "id", Value: 1},
		}).
		SetSkip(int64((page-1)*pageSize)).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer func() {
		_ = cur.Close(ctx) // Cursor decoding finished; releasing server cursor preserves editorial docs slice.
	}()

	var docs []editorialDocRecord
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.EditorialDoc, 0, len(docs))
	for _, d := range docs {
		out = append(out, toEditorialDocModel(d))
	}
	return out, total, nil
}

func (s *OperationsStore) GetEditorialDocByID(ctx context.Context, docID string, docType string, publishedOnly bool) (api.EditorialDoc, error) {
	docID = strings.TrimSpace(docID)
	if docID == "" {
		return api.EditorialDoc{}, api.ErrDocNotFound
	}
	col, err := s.colRead(colEditorialDocs)
	if err != nil {
		return api.EditorialDoc{}, err
	}
	filter := bson.M{"id": docID}
	if dt := strings.TrimSpace(docType); dt != "" {
		filter["docType"] = dt
	}
	if publishedOnly {
		filter["published"] = true
	}
	var doc editorialDocRecord
	if err := col.FindOne(ctx, filter).Decode(&doc); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.EditorialDoc{}, api.ErrDocNotFound
		}
		return api.EditorialDoc{}, err
	}
	return toEditorialDocModel(doc), nil
}

func (s *OperationsStore) GetEditorialDocBySlug(ctx context.Context, docType, slug, locale string, publishedOnly bool) (api.EditorialDoc, error) {
	slug = api.NormalizeSlug(slug)
	if slug == "" {
		return api.EditorialDoc{}, api.ErrDocNotFound
	}
	col, err := s.colRead(colEditorialDocs)
	if err != nil {
		return api.EditorialDoc{}, err
	}
	locale = strings.TrimSpace(locale)

	lookup := func(loc string) (api.EditorialDoc, bool, error) {
		filter := bson.M{
			"docType": strings.TrimSpace(docType),
			"slug":    slug,
			"locale":  loc,
		}
		if publishedOnly {
			filter["published"] = true
		}
		var doc editorialDocRecord
		if err := col.FindOne(ctx, filter).Decode(&doc); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.EditorialDoc{}, false, nil
			}
			return api.EditorialDoc{}, false, err
		}
		return toEditorialDocModel(doc), true, nil
	}

	if locale != "" {
		if found, ok, err := lookup(locale); err != nil || ok {
			return found, err
		}
	}
	if found, ok, err := lookup(""); err != nil || ok {
		return found, err
	}
	// If no locale was specified and none had empty locale, match any published doc with that slug.
	if locale == "" {
		filter := bson.M{"docType": strings.TrimSpace(docType), "slug": slug}
		if publishedOnly {
			filter["published"] = true
		}
		var doc editorialDocRecord
		if err := col.FindOne(ctx, filter).Decode(&doc); err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return api.EditorialDoc{}, api.ErrDocNotFound
			}
			return api.EditorialDoc{}, err
		}
		return toEditorialDocModel(doc), nil
	}
	return api.EditorialDoc{}, api.ErrDocNotFound
}

func (s *OperationsStore) CreateEditorialDoc(ctx context.Context, in api.EditorialDoc) (api.EditorialDoc, error) {
	now := s.nowMilli(in.UpdatedAt)
	in.DocType = api.NormalizeSlug(in.DocType)
	in.Slug = api.NormalizeSlug(in.Slug)
	in.Category = strings.TrimSpace(in.Category)
	in.VersionTag = strings.TrimSpace(in.VersionTag)
	in.Title = strings.TrimSpace(in.Title)
	in.Summary = strings.TrimSpace(in.Summary)
	in.BodyMarkdown = strings.TrimSpace(in.BodyMarkdown)
	in.Locale = strings.TrimSpace(in.Locale)
	in.UpdatedBy = strings.TrimSpace(in.UpdatedBy)
	if err := validateEditorialDoc(in); err != nil {
		return api.EditorialDoc{}, err
	}
	publishedAt := in.PublishedAt
	if in.Published && publishedAt <= 0 {
		publishedAt = now
	}

	id, err := newID(now)
	if err != nil {
		return api.EditorialDoc{}, err
	}
	doc := editorialDocRecord{
		ID:           id,
		DocType:      in.DocType,
		Slug:         in.Slug,
		Category:     in.Category,
		VersionTag:   in.VersionTag,
		Title:        in.Title,
		Summary:      in.Summary,
		BodyMarkdown: in.BodyMarkdown,
		Pinned:       in.Pinned,
		Published:    in.Published,
		PublishedAt:  publishedAt,
		Locale:       in.Locale,
		CreatedAt:    now,
		UpdatedAt:    now,
		UpdatedBy:    in.UpdatedBy,
	}
	col, err := s.colPrimary(colEditorialDocs)
	if err != nil {
		return api.EditorialDoc{}, err
	}
	if _, err := col.InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return api.EditorialDoc{}, api.ErrDocSlugTaken
		}
		return api.EditorialDoc{}, err
	}
	return toEditorialDocModel(doc), nil
}

func (s *OperationsStore) UpdateEditorialDoc(ctx context.Context, docID string, patch api.EditorialDocPatch) (api.EditorialDoc, error) {
	docID = strings.TrimSpace(docID)
	if docID == "" {
		return api.EditorialDoc{}, api.ErrDocNotFound
	}
	col, err := s.colPrimary(colEditorialDocs)
	if err != nil {
		return api.EditorialDoc{}, err
	}
	var existing editorialDocRecord
	if err := col.FindOne(ctx, bson.M{"id": docID}).Decode(&existing); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.EditorialDoc{}, api.ErrDocNotFound
		}
		return api.EditorialDoc{}, err
	}

	merged := toEditorialDocModel(existing)
	if patch.DocType != nil {
		merged.DocType = api.NormalizeSlug(*patch.DocType)
	}
	if patch.Slug != nil {
		merged.Slug = api.NormalizeSlug(*patch.Slug)
	}
	if patch.Category != nil {
		merged.Category = strings.TrimSpace(*patch.Category)
	}
	if patch.VersionTag != nil {
		merged.VersionTag = strings.TrimSpace(*patch.VersionTag)
	}
	if patch.Title != nil {
		merged.Title = strings.TrimSpace(*patch.Title)
	}
	if patch.Summary != nil {
		merged.Summary = strings.TrimSpace(*patch.Summary)
	}
	if patch.BodyMarkdown != nil {
		merged.BodyMarkdown = strings.TrimSpace(*patch.BodyMarkdown)
	}
	if patch.Pinned != nil {
		merged.Pinned = *patch.Pinned
	}
	if patch.Published != nil {
		merged.Published = *patch.Published
	}
	if patch.PublishedAt != nil {
		merged.PublishedAt = *patch.PublishedAt
	}
	if patch.Locale != nil {
		merged.Locale = strings.TrimSpace(*patch.Locale)
	}
	merged.UpdatedAt = s.nowMilli(patch.UpdatedAt)
	merged.UpdatedBy = strings.TrimSpace(patch.UpdatedBy)
	if merged.Published && merged.PublishedAt <= 0 {
		merged.PublishedAt = merged.UpdatedAt
	}

	if err := validateEditorialDoc(merged); err != nil {
		return api.EditorialDoc{}, err
	}

	_, err = col.UpdateOne(ctx, bson.M{"id": docID}, bson.M{
		"$set": bson.M{
			"docType":      merged.DocType,
			"slug":         merged.Slug,
			"category":     merged.Category,
			"versionTag":   merged.VersionTag,
			"title":        merged.Title,
			"summary":      merged.Summary,
			"bodyMarkdown": merged.BodyMarkdown,
			"pinned":       merged.Pinned,
			"published":    merged.Published,
			"publishedAt":  merged.PublishedAt,
			"locale":       merged.Locale,
			"updatedAt":    merged.UpdatedAt,
			"updatedBy":    merged.UpdatedBy,
		},
	})
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return api.EditorialDoc{}, api.ErrDocSlugTaken
		}
		return api.EditorialDoc{}, err
	}
	return merged, nil
}

func (s *OperationsStore) DeleteEditorialDoc(ctx context.Context, docID string) error {
	docID = strings.TrimSpace(docID)
	if docID == "" {
		return api.ErrDocNotFound
	}
	col, err := s.colPrimary(colEditorialDocs)
	if err != nil {
		return err
	}
	res, err := col.DeleteOne(ctx, bson.M{"id": docID})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return api.ErrDocNotFound
	}
	return nil
}
