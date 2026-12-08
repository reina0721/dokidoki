package store

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
)

type Settings struct {
	QueryTimeout time.Duration
}

type Tags struct {
	Store    datastore.Store
	Clock    clock.Source
	Observer telemetry.Observer
	Settings Settings
}

type localizedNameDoc struct {
	Locale      string   `store:"locale"`
	PrimaryName string   `store:"primaryName"`
	Aliases     []string `store:"aliases,omitempty"`
}

type featuredWorkDoc struct {
	Kind    string `store:"kind"`
	ID      string `store:"id"`
	Order   int    `store:"order"`
	AddedBy string `store:"addedBy,omitempty"`
	AddedAt int64  `store:"addedAt,omitempty"`
}

type tagDoc struct {
	TagID           int64              `store:"tagId"`
	DefaultLocale   string             `store:"defaultLocale"`
	Names           []localizedNameDoc `store:"names"`
	WikiDescription map[string]string  `store:"wikiDescription,omitempty"`
	WikiSummary     map[string]string  `store:"wikiSummary,omitempty"`
	CoverKey        string             `store:"coverKey,omitempty"`
	ParentTagIDs    []int64            `store:"parentTagIds,omitempty"`
	MergedIntoTagID int64              `store:"mergedIntoTagId,omitempty"`
	Locked          bool               `store:"locked,omitempty"`
	AutoLockExempt  bool               `store:"autoLockExempt,omitempty"`
	LockReason      string             `store:"lockReason,omitempty"`
	LockedByAccount string             `store:"lockedByAccountId,omitempty"`
	LockedAt        int64              `store:"lockedAt,omitempty"`
	UsageCount      int64              `store:"usageCount,omitempty"`
	SubscriberCount int64              `store:"subscriberCount,omitempty"`
	FeaturedWorks   []featuredWorkDoc  `store:"featuredWorks,omitempty"`
	CreatedAt       int64              `store:"createdAt"`
	UpdatedAt       int64              `store:"updatedAt"`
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

// ProjectLocalizedText picks the best localized text entry from a locale->text map
// following the same BCP-47 fallback chain as ProjectDisplay.
func ProjectLocalizedText(entries map[string]string, defaultLocale string, accepted []string) (text, locale string) {
	if len(entries) == 0 {
		return "", ""
	}
	type pair struct {
		locale string
		text   string
	}
	byLocale := make(map[string]pair, len(entries))
	keys := slices.Sorted(maps.Keys(entries))
	for _, k := range keys {
		val := strings.TrimSpace(entries[k])
		if val == "" {
			continue
		}
		byLocale[strings.ToLower(expression.NormalizeLocale(k))] = pair{locale: k, text: val}
	}
	if len(byLocale) == 0 {
		return "", ""
	}
	for _, cand := range accepted {
		norm := strings.ToLower(expression.NormalizeLocale(cand))
		if p, ok := byLocale[norm]; ok {
			return p.text, p.locale
		}
		if base, _, cut := strings.Cut(norm, "-"); cut {
			if p, ok := byLocale[base]; ok {
				return p.text, p.locale
			}
		}
	}
	defNorm := strings.ToLower(expression.NormalizeLocale(defaultLocale))
	if p, ok := byLocale[defNorm]; ok {
		return p.text, p.locale
	}
	if base, _, cut := strings.Cut(defNorm, "-"); cut {
		if p, ok := byLocale[base]; ok {
			return p.text, p.locale
		}
	}
	if p, ok := byLocale["en"]; ok {
		return p.text, p.locale
	}
	for _, k := range keys {
		if val := strings.TrimSpace(entries[k]); val != "" {
			return val, k
		}
	}
	return "", ""
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	return maps.Clone(in)
}

func toAPITag(d tagDoc, accepted []string) api.Tag {
	names := make([]api.LocalizedName, 0, len(d.Names))
	for _, n := range d.Names {
		aliases := n.Aliases
		if aliases == nil {
			aliases = []string{}
		} else {
			aliases = slices.Clone(aliases)
		}
		names = append(names, api.LocalizedName{
			Locale:      n.Locale,
			PrimaryName: n.PrimaryName,
			Aliases:     aliases,
		})
	}
	dispName, dispLocale := ProjectDisplay(names, d.DefaultLocale, accepted)

	var featured []api.TagFeaturedWork
	if len(d.FeaturedWorks) > 0 {
		featured = make([]api.TagFeaturedWork, 0, len(d.FeaturedWorks))
		for _, fw := range d.FeaturedWorks {
			featured = append(featured, api.TagFeaturedWork{
				Kind:    fw.Kind,
				ID:      fw.ID,
				Order:   fw.Order,
				AddedBy: fw.AddedBy,
				AddedAt: fw.AddedAt,
			})
		}
	}

	return api.Tag{
		TagID:           d.TagID,
		DefaultLocale:   d.DefaultLocale,
		Names:           names,
		DisplayName:     dispName,
		DisplayLocale:   dispLocale,
		WikiDescription: cloneStringMap(d.WikiDescription),
		WikiSummary:     cloneStringMap(d.WikiSummary),
		CoverKey:        d.CoverKey,
		ParentTagIDs:    slices.Clone(d.ParentTagIDs),
		MergedIntoTagID: d.MergedIntoTagID,
		Locked:          d.Locked,
		AutoLockExempt:  d.AutoLockExempt,
		LockReason:      d.LockReason,
		LockedByAccount: d.LockedByAccount,
		LockedAt:        d.LockedAt,
		UsageCount:      d.UsageCount,
		SubscriberCount: d.SubscriberCount,
		FeaturedWorks:   featured,
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}

func (s *Tags) requireStore() (datastore.Store, error) {
	if s == nil || s.Store == nil {
		return nil, errors.New("tags datastore unavailable")
	}
	return s.Store, nil
}

func nextTagID(ctx context.Context, st datastore.Store) (int64, error) {
	var last struct {
		ID int64 `store:"tagId"`
	}
	err := st.Collection(collectionTags).FindOne(
		ctx,
		datastore.All(),
		datastore.FindOneOptions{
			Sort:       []datastore.SortField{datastore.Desc("tagId")},
			Projection: []string{"tagId"},
		},
		&last,
	)
	if err != nil && !errors.Is(err, datastore.ErrNotFound) {
		return 0, err
	}
	if last.ID > 0 {
		if _, err := st.EnsureSequenceAtLeast(ctx, tagSequenceKey, last.ID); err != nil {
			return 0, err
		}
	}
	return st.NextSequence(ctx, tagSequenceKey, 1)
}

func primaryNamesFromLocalized(names []api.LocalizedName) []string {
	out := make([]string, 0, len(names))
	for _, n := range names {
		if n.PrimaryName != "" {
			out = append(out, n.PrimaryName)
		}
	}
	return out
}

func (s *Tags) hasDuplicatePrimaryName(ctx context.Context, st datastore.Store, primaryNames []string, excludeTagID int64) (bool, error) {
	if len(primaryNames) == 0 {
		return false, nil
	}
	filter := datastore.In("names.primaryName", primaryNames)
	if excludeTagID > 0 {
		filter = datastore.And(filter, datastore.Ne("tagId", excludeTagID))
	}
	cnt, err := st.Collection(collectionTags).Count(ctx, filter)
	if err != nil {
		return false, err
	}
	return cnt > 0, nil
}

func (s *Tags) Create(ctx context.Context, in api.CreateInput) (api.Tag, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Tag{}, err
	}
	var saved tagDoc
	err = st.WithinTx(ctx, func(tx context.Context) error {
		dup, err := s.hasDuplicatePrimaryName(tx, st, primaryNamesFromLocalized(in.Names), 0)
		if err != nil {
			return err
		}
		if dup {
			return api.ErrDuplicate
		}
		id, err := nextTagID(tx, st)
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
		err = st.Collection(collectionTags).InsertOne(tx, saved)
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.ErrDuplicate
		}
		return err
	})
	if err != nil {
		return api.Tag{}, err
	}
	return toAPITag(saved, nil), nil
}

func (s *Tags) Update(ctx context.Context, in api.UpdateInput) (api.Tag, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Tag{}, err
	}
	var updated tagDoc
	err = st.WithinTx(ctx, func(tx context.Context) error {
		if len(in.Names) > 0 {
			dup, err := s.hasDuplicatePrimaryName(tx, st, primaryNamesFromLocalized(in.Names), in.TagID)
			if err != nil {
				return err
			}
			if dup {
				return api.ErrDuplicate
			}
		}
		mut := datastore.NewMutation().Set("updatedAt", in.Now)
		if in.DefaultLocale != nil {
			mut = mut.Set("defaultLocale", *in.DefaultLocale)
		}
		if len(in.Names) > 0 {
			docs := make([]localizedNameDoc, 0, len(in.Names))
			for _, n := range in.Names {
				docs = append(docs, localizedNameDoc{Locale: n.Locale, PrimaryName: n.PrimaryName, Aliases: n.Aliases})
			}
			mut = mut.Set("names", docs)
		}
		err := st.Collection(collectionTags).FindOneAndUpdate(
			tx,
			datastore.Eq("tagId", in.TagID),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&updated,
		)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrNotFound
		}
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.ErrDuplicate
		}
		return err
	})
	if err != nil {
		return api.Tag{}, err
	}
	return toAPITag(updated, nil), nil
}

func (s *Tags) Delete(ctx context.Context, tagID int64) error {
	st, err := s.requireStore()
	if err != nil {
		return err
	}
	return st.WithinTx(ctx, func(tx context.Context) error {
		deleted, err := st.Collection(collectionTags).DeleteOne(tx, datastore.Eq("tagId", tagID))
		if err != nil {
			return err
		}
		if deleted == 0 {
			return api.ErrNotFound
		}
		if _, err := st.Collection(collectionSubscriptions).DeleteMany(tx, datastore.Eq("tagId", tagID)); err != nil {
			return err
		}
		if _, err := st.Collection(collectionTags).UpdateMany(
			tx,
			datastore.Eq("parentTagIds", tagID),
			datastore.NewMutation().Pull("parentTagIds", tagID),
		); err != nil {
			return err
		}
		if _, err := st.Collection(collectionTags).UpdateMany(
			tx,
			datastore.Eq("mergedIntoTagId", tagID),
			datastore.NewMutation().Unset("mergedIntoTagId"),
		); err != nil {
			return err
		}
		return nil
	})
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
	st, err := s.requireStore()
	if err != nil {
		return nil, 0, err
	}
	col := st.Collection(collectionTags)
	var clauses []datastore.Filter
	if len(q.IDs) > 0 {
		clauses = append(clauses, datastore.In("tagId", q.IDs))
	}
	if term := strings.TrimSpace(q.Query); term != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("names.primaryName", term, true),
			datastore.Contains("names.aliases", term, true),
		))
	}
	filter := datastore.And(clauses...)
	total, err = col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Tag{}, 0, nil
	}
	skip := int64((q.Page - 1) * q.PageSize)
	var docs []tagDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Asc("tagId")},
		Skip:  skip,
		Limit: int64(q.PageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	items = make([]api.Tag, 0, len(docs))
	for _, d := range docs {
		items = append(items, toAPITag(d, q.AcceptedLocales))
	}
	return items, total, nil
}

func (s *Tags) GetByID(ctx context.Context, tagID int64, acceptedLocales []string) (api.Tag, error) {
	st, err := s.requireStore()
	if err != nil {
		return api.Tag{}, err
	}
	var doc tagDoc
	err = st.Collection(collectionTags).FindOne(ctx, datastore.Eq("tagId", tagID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Tag{}, api.ErrNotFound
	}
	if err != nil {
		return api.Tag{}, err
	}
	return toAPITag(doc, acceptedLocales), nil
}

// SearchLocalTags satisfies fallback federated search for kind "tag".
func (s *Tags) SearchLocalTags(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error) {
	if s.Settings.QueryTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.Settings.QueryTimeout)
		defer cancel()
	}
	st, err := s.requireStore()
	if err != nil {
		return nil, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	clauses := []datastore.Filter{
		datastore.Or(
			datastore.Exists("mergedIntoTagId", false),
			datastore.Eq("mergedIntoTagId", int64(0)),
		),
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("names.primaryName", kw, true),
			datastore.Contains("names.aliases", kw, true),
		))
	}
	if q.PublishedFrom != nil {
		clauses = append(clauses, datastore.Gte("createdAt", *q.PublishedFrom))
	}
	if q.PublishedTo != nil {
		clauses = append(clauses, datastore.Lte("createdAt", *q.PublishedTo))
	}
	sortSpec := []datastore.SortField{
		datastore.Desc("subscriberCount"),
		datastore.Desc("usageCount"),
		datastore.Asc("tagId"),
	}
	if strings.EqualFold(strings.TrimSpace(q.SortBy), "latest") {
		sortSpec = []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("tagId")}
	}
	var docs []tagDoc
	if err := st.Collection(collectionTags).Find(
		ctx,
		datastore.And(clauses...),
		datastore.FindOptions{Sort: sortSpec, Limit: int64(limit)},
		&docs,
	); err != nil {
		return nil, err
	}
	out := make([]content.SearchItem, 0, len(docs))
	for _, d := range docs {
		t := toAPITag(d, nil)
		snippet, _ := ProjectLocalizedText(t.WikiSummary, t.DefaultLocale, nil)
		allTerms := collectTagTerms(d)
		out = append(out, content.SearchItem{
			Kind:          "tag",
			ID:            strconv.FormatInt(t.TagID, 10),
			Title:         t.DisplayName,
			Snippet:       snippet,
			CoverURL:      t.CoverKey,
			Tags:          allTerms,
			Views:         t.UsageCount,
			FavoriteCount: t.SubscriberCount,
			PublishedAt:   t.CreatedAt,
			Score:         float64(t.SubscriberCount*2 + t.UsageCount),
		})
	}
	return out, nil
}
