package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/cocreate/api"
)

// ListAdminPolls lists polls with optional keyword, status, and creator filters for moderation.
func (s *CocreateStore) ListAdminPolls(ctx context.Context, status string, creatorUID int64, keyword string, page, pageSize int) ([]api.Poll, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	var clauses []datastore.Filter
	if status != "" && status != "all" {
		clauses = append(clauses, datastore.Eq("status", status))
	}
	if creatorUID > 0 {
		clauses = append(clauses, datastore.Eq("creatorUid", creatorUID))
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", kw, true),
			datastore.Contains("description", kw, true),
		))
	}
	var filter datastore.Filter
	if len(clauses) > 0 {
		filter = datastore.And(clauses...)
	}
	total, err := ds.Collection(colPolls).Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Poll{}, 0, nil
	}
	page, pageSize = normalizePage(page, pageSize, 20, 100)
	var docs []pollDoc
	if err := ds.Collection(colPolls).Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("pollId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Poll, len(docs))
	for i, d := range docs {
		out[i] = fromPollDoc(d)
	}
	return out, total, nil
}

// DeletePollAdmin removes a poll and its votes atomically, then detaches option assets.
func (s *CocreateStore) DeletePollAdmin(ctx context.Context, pollID string) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	var doc pollDoc
	err = ds.WithinTx(ctx, func(txCtx context.Context) error {
		if fErr := ds.Collection(colPolls).FindOne(txCtx, datastore.Eq("pollId", pollID), datastore.FindOneOptions{}, &doc); fErr != nil {
			if errors.Is(fErr, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return fErr
		}
		if _, dErr := ds.Collection(colPollVotes).DeleteMany(txCtx, datastore.Eq("pollId", pollID)); dErr != nil {
			return dErr
		}
		_, dErr := ds.Collection(colPolls).DeleteOne(txCtx, datastore.Eq("pollId", pollID))
		return dErr
	})
	if err != nil {
		return err
	}
	if s.References != nil {
		slots := make([]string, 0, len(doc.Options))
		for _, opt := range doc.Options {
			if opt.ImageKey != "" {
				slots = append(slots, "option/"+opt.OptionID)
			}
		}
		s.detachPollOptionImages(ds.DetachTx(ctx), doc.CreatorAccountID, pollID, slots)
	}
	return nil
}

// ListAdminDebates lists debates with optional keyword, status, and creator filters for moderation.
func (s *CocreateStore) ListAdminDebates(ctx context.Context, status string, creatorUID int64, keyword string, page, pageSize int) ([]api.Debate, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	var clauses []datastore.Filter
	if status != "" && status != "all" {
		clauses = append(clauses, datastore.Eq("status", status))
	}
	if creatorUID > 0 {
		clauses = append(clauses, datastore.Eq("creatorUid", creatorUID))
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", kw, true),
			datastore.Contains("description", kw, true),
		))
	}
	var filter datastore.Filter
	if len(clauses) > 0 {
		filter = datastore.And(clauses...)
	}
	total, err := ds.Collection(colDebates).Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Debate{}, 0, nil
	}
	page, pageSize = normalizePage(page, pageSize, 20, 100)
	var docs []debateDoc
	if err := ds.Collection(colDebates).Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("debateId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Debate, len(docs))
	for i, d := range docs {
		out[i] = fromDebateDoc(d)
	}
	return out, total, nil
}

// DeleteDebateAdmin removes a debate and its stances, comments, and danmaku atomically.
func (s *CocreateStore) DeleteDebateAdmin(ctx context.Context, debateID string) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	return ds.WithinTx(ctx, func(txCtx context.Context) error {
		var doc debateDoc
		if fErr := ds.Collection(colDebates).FindOne(txCtx, datastore.Eq("debateId", debateID), datastore.FindOneOptions{}, &doc); fErr != nil {
			if errors.Is(fErr, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return fErr
		}
		if _, dErr := ds.Collection(colDebateStances).DeleteMany(txCtx, datastore.Eq("debateId", debateID)); dErr != nil {
			return dErr
		}
		if _, dErr := ds.Collection(colDebateComments).DeleteMany(txCtx, datastore.Eq("debateId", debateID)); dErr != nil {
			return dErr
		}
		if _, dErr := ds.Collection(colDebateDanmaku).DeleteMany(txCtx, datastore.Eq("debateId", debateID)); dErr != nil {
			return dErr
		}
		_, dErr := ds.Collection(colDebates).DeleteOne(txCtx, datastore.Eq("debateId", debateID))
		return dErr
	})
}

// ListAdminForms lists forms with optional kind, status, ownerUid, and keyword filters for moderation.
func (s *CocreateStore) ListAdminForms(ctx context.Context, kind, status string, ownerUID int64, keyword string, page, pageSize int) ([]api.Form, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	var clauses []datastore.Filter
	if kind != "" && kind != "all" {
		clauses = append(clauses, datastore.Eq("kind", kind))
	}
	if status != "" && status != "all" {
		clauses = append(clauses, datastore.Eq("status", status))
	}
	if ownerUID > 0 {
		clauses = append(clauses, datastore.Eq("ownerUid", ownerUID))
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		clauses = append(clauses, datastore.Or(
			datastore.Contains("title", kw, true),
			datastore.Contains("description", kw, true),
		))
	}
	var filter datastore.Filter
	if len(clauses) > 0 {
		filter = datastore.And(clauses...)
	}
	total, err := ds.Collection(colForms).Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.Form{}, 0, nil
	}
	page, pageSize = normalizePage(page, pageSize, 20, 100)
	var docs []formDoc
	if err := ds.Collection(colForms).Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("formId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.Form, len(docs))
	for i, d := range docs {
		out[i] = fromFormDoc(d)
	}
	return out, total, nil
}

// DeleteFormAdmin removes a form and its submissions and export jobs atomically.
func (s *CocreateStore) DeleteFormAdmin(ctx context.Context, formID string) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	return ds.WithinTx(ctx, func(txCtx context.Context) error {
		var doc formDoc
		if fErr := ds.Collection(colForms).FindOne(txCtx, datastore.Eq("formId", formID), datastore.FindOneOptions{}, &doc); fErr != nil {
			if errors.Is(fErr, datastore.ErrNotFound) {
				return api.ErrNotFound
			}
			return fErr
		}
		if _, dErr := ds.Collection(colFormSubmissions).DeleteMany(txCtx, datastore.Eq("formId", formID)); dErr != nil {
			return dErr
		}
		if _, dErr := ds.Collection(colFormExports).DeleteMany(txCtx, datastore.Eq("formId", formID)); dErr != nil {
			return dErr
		}
		_, dErr := ds.Collection(colForms).DeleteOne(txCtx, datastore.Eq("formId", formID))
		return dErr
	})
}
