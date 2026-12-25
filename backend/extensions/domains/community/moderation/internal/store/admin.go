package store

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
)

// ReopenCaseRecord transitions a resolved or dismissed moderation case back to open status.
func (s *ModerationStore) ReopenCaseRecord(ctx context.Context, caseID, reviewerID, reason string, now int64) (api.ModerationCase, error) {
	ds, err := s.store()
	if err != nil {
		return api.ModerationCase{}, err
	}
	now = s.nowMillis(now)
	col := ds.Collection(colCases)
	var doc moderationCaseDoc
	err = col.FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("caseId", strings.TrimSpace(caseID)),
			datastore.In("status", []string{api.CaseStatusResolved, api.CaseStatusDismissed}),
		),
		datastore.NewMutation().
			Set("status", api.CaseStatusOpen).
			Set("decision", "").
			Set("resolutionNote", strings.TrimSpace(reason)).
			Set("violationClause", "").
			Set("resolvedBy", "").
			Set("resolvedAt", int64(0)).
			Set("leasedBy", "").
			Set("leasedAt", int64(0)).
			Set("leaseExpiresAt", int64(0)).
			Set("updatedAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&doc,
	)
	if err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			if _, gErr := s.GetCase(ctx, caseID); gErr != nil {
				return api.ModerationCase{}, gErr
			}
			return api.ModerationCase{}, api.ErrInvalidState
		}
		return api.ModerationCase{}, err
	}
	return toAPICase(doc), nil
}

// ListAdminJuryCases returns a paginated directory of Discipline Jury cases for administrators.
func (s *ModerationStore) ListAdminJuryCases(ctx context.Context, status string, page, pageSize int) ([]api.JuryCase, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	filter := datastore.All()
	if st := strings.ToLower(strings.TrimSpace(status)); st != "" && st != "all" {
		filter = datastore.Eq("status", st)
	}
	col := ds.Collection(colJuryCases)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.JuryCase{}, 0, nil
	}
	var docs []juryCaseDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("juryCaseId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.JuryCase, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIJuryCase(d))
	}
	return out, total, nil
}

// OverrideJuryCase settles or overrides a Discipline Jury case verdict administratively.
func (s *ModerationStore) OverrideJuryCase(ctx context.Context, juryCaseID, finalVerdict string, now int64) (api.JuryCase, error) {
	ds, err := s.store()
	if err != nil {
		return api.JuryCase{}, err
	}
	now = s.nowMillis(now)
	var doc juryCaseDoc
	err = ds.Collection(colJuryCases).FindOneAndUpdate(
		ctx,
		datastore.Eq("juryCaseId", strings.TrimSpace(juryCaseID)),
		datastore.NewMutation().
			Set("status", api.JuryCaseSettled).
			Set("finalVerdict", strings.ToLower(strings.TrimSpace(finalVerdict))).
			Set("settledAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&doc,
	)
	if err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.JuryCase{}, api.ErrNotFound
		}
		return api.JuryCase{}, err
	}
	return toAPIJuryCase(doc), nil
}

// ListAdminCommunityNotes lists Community Notes globally across targets for admin oversight.
func (s *ModerationStore) ListAdminCommunityNotes(ctx context.Context, status, targetType, query string, page, pageSize int) ([]api.CommunityNote, int64, error) {
	ds, err := s.store()
	if err != nil {
		return nil, 0, err
	}
	page, pageSize = normalizePage(page, pageSize)
	var conds []datastore.Filter
	if st := strings.ToLower(strings.TrimSpace(status)); st != "" && st != "all" {
		conds = append(conds, datastore.Eq("status", st))
	}
	if tt := strings.ToLower(strings.TrimSpace(targetType)); tt != "" && tt != "all" {
		conds = append(conds, datastore.Eq("targetType", tt))
	}
	if kw := strings.TrimSpace(query); kw != "" {
		conds = append(conds, datastore.Or(
			datastore.Contains("noteId", kw, true),
			datastore.Contains("targetRef", kw, true),
			datastore.Contains("summary", kw, true),
		))
	}
	filter := datastore.And(conds...)
	col := ds.Collection(colCommunityNotes)
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.CommunityNote{}, 0, nil
	}
	var docs []communityNoteDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("updatedAt"), datastore.Desc("noteId")},
		Skip:  int64((page - 1) * pageSize),
		Limit: int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	out := make([]api.CommunityNote, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICommunityNote(d))
	}
	return out, total, nil
}

// OverrideCommunityNoteStatus administratively overrides a Community Note's publication status.
func (s *ModerationStore) OverrideCommunityNoteStatus(ctx context.Context, noteID, status string, now int64) (api.CommunityNote, error) {
	ds, err := s.store()
	if err != nil {
		return api.CommunityNote{}, err
	}
	now = s.nowMillis(now)
	mut := datastore.NewMutation().
		Set("status", status).
		Set("updatedAt", now)
	if status == api.NoteStatusHelpful {
		mut = mut.Set("publishedAt", now)
	} else {
		mut = mut.Set("publishedAt", int64(0))
	}
	var doc communityNoteDoc
	err = ds.Collection(colCommunityNotes).FindOneAndUpdate(
		ctx,
		datastore.Eq("noteId", strings.TrimSpace(noteID)),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&doc,
	)
	if err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.CommunityNote{}, api.ErrNotFound
		}
		return api.CommunityNote{}, err
	}
	return toAPICommunityNote(doc), nil
}
