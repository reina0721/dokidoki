package store

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
)

type editorialDocRecord struct {
	ID           string `store:"id"`
	DocType      string `store:"docType"`
	Slug         string `store:"slug"`
	Category     string `store:"category"`
	VersionTag   string `store:"versionTag"`
	Title        string `store:"title"`
	Summary      string `store:"summary"`
	BodyMarkdown string `store:"bodyMarkdown"`
	Pinned       bool   `store:"pinned"`
	Published    bool   `store:"published"`
	PublishedAt  int64  `store:"publishedAt"`
	Locale       string `store:"locale"`
	CreatedAt    int64  `store:"createdAt"`
	UpdatedAt    int64  `store:"updatedAt"`
	UpdatedBy    string `store:"updatedBy"`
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
	col, err := s.col(colEditorialDocs)
	if err != nil {
		return nil, 0, err
	}

	var conds []datastore.Filter
	if dt := strings.TrimSpace(q.DocType); dt != "" {
		conds = append(conds, datastore.Eq("docType", dt))
	}
	if cat := strings.TrimSpace(q.Category); cat != "" {
		conds = append(conds, datastore.Eq("category", cat))
	}
	if q.PublishedOnly {
		conds = append(conds, datastore.Eq("published", true))
	} else if q.Published != nil {
		conds = append(conds, datastore.Eq("published", *q.Published))
	}
	if loc := strings.TrimSpace(q.Locale); loc != "" {
		if q.PublishedOnly {
			conds = append(conds, datastore.In("locale", []string{loc, ""}))
		} else {
			conds = append(conds, datastore.Eq("locale", loc))
		}
	}
	if search := strings.TrimSpace(q.Query); search != "" {
		conds = append(conds, datastore.Or(
			datastore.Contains("title", search, true),
			datastore.Contains("summary", search, true),
			datastore.Contains("bodyMarkdown", search, true),
		))
	}
	filter := datastore.And(conds...)

	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	page, pageSize := normalizePagination(q.Page, q.PageSize)
	var docs []editorialDocRecord
	err = col.Find(ctx, filter, datastore.FindOptions{
		Sort: []datastore.SortField{
			datastore.Desc("pinned"),
			datastore.Desc("publishedAt"),
			datastore.Desc("updatedAt"),
			datastore.Asc("id"),
		},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs)
	if err != nil {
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
	col, err := s.col(colEditorialDocs)
	if err != nil {
		return api.EditorialDoc{}, err
	}
	conds := []datastore.Filter{datastore.Eq("id", docID)}
	if dt := strings.TrimSpace(docType); dt != "" {
		conds = append(conds, datastore.Eq("docType", dt))
	}
	if publishedOnly {
		conds = append(conds, datastore.Eq("published", true))
	}
	var doc editorialDocRecord
	if err := col.FindOne(ctx, datastore.And(conds...), datastore.FindOneOptions{}, &doc); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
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
	col, err := s.col(colEditorialDocs)
	if err != nil {
		return api.EditorialDoc{}, err
	}
	locale = strings.TrimSpace(locale)

	lookup := func(loc string) (api.EditorialDoc, bool, error) {
		conds := []datastore.Filter{
			datastore.Eq("docType", strings.TrimSpace(docType)),
			datastore.Eq("slug", slug),
			datastore.Eq("locale", loc),
		}
		if publishedOnly {
			conds = append(conds, datastore.Eq("published", true))
		}
		var doc editorialDocRecord
		if err := col.FindOne(ctx, datastore.And(conds...), datastore.FindOneOptions{}, &doc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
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
		conds := []datastore.Filter{
			datastore.Eq("docType", strings.TrimSpace(docType)),
			datastore.Eq("slug", slug),
		}
		if publishedOnly {
			conds = append(conds, datastore.Eq("published", true))
		}
		var doc editorialDocRecord
		if err := col.FindOne(ctx, datastore.And(conds...), datastore.FindOneOptions{}, &doc); err != nil {
			if errors.Is(err, datastore.ErrNotFound) {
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
	col, err := s.col(colEditorialDocs)
	if err != nil {
		return api.EditorialDoc{}, err
	}
	if err := col.InsertOne(ctx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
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
	col, err := s.col(colEditorialDocs)
	if err != nil {
		return api.EditorialDoc{}, err
	}
	var existing editorialDocRecord
	if err := col.FindOne(ctx, datastore.Eq("id", docID), datastore.FindOneOptions{}, &existing); err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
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

	mut := datastore.NewMutation().
		Set("docType", merged.DocType).
		Set("slug", merged.Slug).
		Set("category", merged.Category).
		Set("versionTag", merged.VersionTag).
		Set("title", merged.Title).
		Set("summary", merged.Summary).
		Set("bodyMarkdown", merged.BodyMarkdown).
		Set("pinned", merged.Pinned).
		Set("published", merged.Published).
		Set("publishedAt", merged.PublishedAt).
		Set("locale", merged.Locale).
		Set("updatedAt", merged.UpdatedAt).
		Set("updatedBy", merged.UpdatedBy)
	if _, err := col.UpdateOne(ctx, datastore.Eq("id", docID), mut, false); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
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
	col, err := s.col(colEditorialDocs)
	if err != nil {
		return err
	}
	deleted, err := col.DeleteOne(ctx, datastore.Eq("id", docID))
	if err != nil {
		return err
	}
	if deleted == 0 {
		return api.ErrDocNotFound
	}
	return nil
}
