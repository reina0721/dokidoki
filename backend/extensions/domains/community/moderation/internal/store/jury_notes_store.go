package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
)

// --- 6. Discipline Jury ---

func (s *ModerationStore) UpsertJuryMember(ctx context.Context, m api.JuryMember) (api.JuryMember, error) {
	ds, err := s.store()
	if err != nil {
		return api.JuryMember{}, err
	}
	now := s.nowMillis(m.UpdatedAt)
	var doc juryMemberDoc
	err = ds.Collection(colJuryMembers).FindOneAndUpdate(
		ctx,
		datastore.Eq("accountId", m.AccountID),
		datastore.NewMutation().
			Set("uid", m.UID).
			Set("status", m.Status).
			Set("updatedAt", now).
			SetOnInsert("accountId", m.AccountID).
			SetOnInsert("totalVotes", int64(0)).
			SetOnInsert("consensusVotes", int64(0)).
			SetOnInsert("joinedAt", now),
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&doc,
	)
	if err != nil {
		return api.JuryMember{}, err
	}
	return toAPIJuryMember(doc), nil
}

func (s *ModerationStore) GetJuryMember(ctx context.Context, accountID string) (api.JuryMember, bool, error) {
	ds, err := s.store()
	if err != nil {
		return api.JuryMember{}, false, err
	}
	var doc juryMemberDoc
	err = ds.Collection(colJuryMembers).FindOne(ctx, datastore.Eq("accountId", accountID), datastore.FindOneOptions{}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.JuryMember{}, false, nil
	}
	if err != nil {
		return api.JuryMember{}, false, err
	}
	return toAPIJuryMember(doc), true, nil
}

func (s *ModerationStore) CreateJuryCase(ctx context.Context, jc api.JuryCase) (api.JuryCase, error) {
	ds, err := s.store()
	if err != nil {
		return api.JuryCase{}, err
	}
	now := s.nowMillis(jc.CreatedAt)
	id, err := s.newID(now)
	if err != nil {
		return api.JuryCase{}, err
	}
	reps := jc.ReporterAccountIDs
	if reps == nil {
		reps = []string{}
	}
	doc := juryCaseDoc{
		JuryCaseID:         id,
		SourceCaseID:       jc.SourceCaseID,
		TargetType:         jc.TargetType,
		TargetID:           jc.TargetID,
		SubjectAccountID:   jc.SubjectAccountID,
		ReporterAccountIDs: reps,
		ReasonCategory:     jc.ReasonCategory,
		ScrubbedTitle:      jc.ScrubbedTitle,
		ScrubbedBody:       jc.ScrubbedBody,
		ScrubbedContext:    jc.ScrubbedContext,
		Status:             api.JuryCaseOpen,
		CreatedBy:          jc.CreatedBy,
		CreatedAt:          now,
	}
	if err := ds.Collection(colJuryCases).InsertOne(ctx, doc); err != nil {
		return api.JuryCase{}, err
	}
	return toAPIJuryCase(doc), nil
}

func (s *ModerationStore) GetJuryCase(ctx context.Context, juryCaseID string) (api.JuryCase, error) {
	ds, err := s.store()
	if err != nil {
		return api.JuryCase{}, err
	}
	var doc juryCaseDoc
	err = ds.Collection(colJuryCases).FindOne(ctx, datastore.Eq("juryCaseId", juryCaseID), datastore.FindOneOptions{}, &doc)
	if err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.JuryCase{}, api.ErrNotFound
		}
		return api.JuryCase{}, err
	}
	return toAPIJuryCase(doc), nil
}

func (s *ModerationStore) ListOpenJuryCasesForJuror(ctx context.Context, jurorAccountID string, limit int) ([]api.JuryCase, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 32
	}
	// Exclude cases this juror already voted on.
	var votes []struct {
		JuryCaseID string `store:"juryCaseId"`
	}
	if err := ds.Collection(colJuryVotes).Find(ctx, datastore.Eq("jurorAccountId", jurorAccountID), datastore.FindOptions{
		Projection: []string{"juryCaseId"},
	}, &votes); err != nil {
		return nil, err
	}
	votedIDs := make([]string, 0, len(votes))
	for _, v := range votes {
		votedIDs = append(votedIDs, v.JuryCaseID)
	}

	conds := []datastore.Filter{
		datastore.Eq("status", api.JuryCaseOpen),
		datastore.Ne("subjectAccountId", jurorAccountID),
		datastore.Nin("reporterAccountIds", []string{jurorAccountID}),
	}
	if len(votedIDs) > 0 {
		conds = append(conds, datastore.Nin("juryCaseId", votedIDs))
	}

	var docs []juryCaseDoc
	if err := ds.Collection(colJuryCases).Find(ctx, datastore.And(conds...), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Asc("createdAt")},
		Limit: int64(limit),
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.JuryCase, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIJuryCase(d))
	}
	return out, nil
}

func (s *ModerationStore) RecordJuryVote(ctx context.Context, vote api.JuryVote) (api.JuryVote, api.JuryCase, error) {
	ds, err := s.store()
	if err != nil {
		return api.JuryVote{}, api.JuryCase{}, err
	}
	now := s.nowMillis(vote.CreatedAt)
	voteID, err := s.newID(now)
	if err != nil {
		return api.JuryVote{}, api.JuryCase{}, err
	}

	var savedVote api.JuryVote
	var savedCase api.JuryCase

	err = s.withTx(ctx, func(tx context.Context) error {
		votesCol := ds.Collection(colJuryVotes)
		casesCol := ds.Collection(colJuryCases)
		membersCol := ds.Collection(colJuryMembers)

		vDoc := juryVoteDoc{
			VoteID:         voteID,
			JuryCaseID:     vote.JuryCaseID,
			JurorAccountID: vote.JurorAccountID,
			Verdict:        vote.Verdict,
			ReasonTag:      vote.ReasonTag,
			CreatedAt:      now,
		}
		if insErr := votesCol.InsertOne(tx, vDoc); insErr != nil {
			if errors.Is(insErr, datastore.ErrDuplicateKey) {
				return api.ErrAlreadyVoted
			}
			return insErr
		}

		mut := datastore.NewMutation().Inc("totalVotes", 1)
		switch vote.Verdict {
		case api.JuryVerdictViolation:
			mut = mut.Inc("violationVotes", 1)
		case api.JuryVerdictNoViolation:
			mut = mut.Inc("noViolationVotes", 1)
		case api.JuryVerdictAbstain:
			mut = mut.Inc("abstainVotes", 1)
		}

		var cDoc juryCaseDoc
		updErr := casesCol.FindOneAndUpdate(
			tx,
			datastore.And(
				datastore.Eq("juryCaseId", vote.JuryCaseID),
				datastore.Eq("status", api.JuryCaseOpen),
			),
			mut,
			datastore.FindOneAndUpdateOptions{ReturnAfter: true},
			&cDoc,
		)
		if updErr != nil {
			if errors.Is(updErr, datastore.ErrNotFound) {
				return api.ErrInvalidState
			}
			return updErr
		}

		_, _ = membersCol.UpdateOne(
			tx,
			datastore.Eq("accountId", vote.JurorAccountID),
			datastore.NewMutation().Inc("totalVotes", int64(1)).Set("updatedAt", now),
			false,
		)

		savedVote = toAPIJuryVote(vDoc)
		savedCase = toAPIJuryCase(cDoc)
		return nil
	})
	if err != nil {
		return api.JuryVote{}, api.JuryCase{}, err
	}
	return savedVote, savedCase, nil
}

func (s *ModerationStore) TrySettleJuryCase(ctx context.Context, juryCaseID, finalVerdict string, now int64) (api.JuryCase, bool, error) {
	ds, err := s.store()
	if err != nil {
		return api.JuryCase{}, false, err
	}
	now = s.nowMillis(now)
	var doc juryCaseDoc
	err = ds.Collection(colJuryCases).FindOneAndUpdate(
		ctx,
		datastore.And(
			datastore.Eq("juryCaseId", juryCaseID),
			datastore.Eq("status", api.JuryCaseOpen),
		),
		datastore.NewMutation().
			Set("status", api.JuryCaseSettled).
			Set("finalVerdict", finalVerdict).
			Set("settledAt", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&doc,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.JuryCase{}, false, nil
	}
	if err != nil {
		return api.JuryCase{}, false, err
	}
	return toAPIJuryCase(doc), true, nil
}

func (s *ModerationStore) RecordJurorConsensusOutcome(ctx context.Context, juryCaseID, finalVerdict string, now int64) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	if finalVerdict != api.JuryVerdictViolation && finalVerdict != api.JuryVerdictNoViolation {
		return nil
	}
	var aligned []juryVoteDoc
	if err := ds.Collection(colJuryVotes).Find(ctx, datastore.And(
		datastore.Eq("juryCaseId", juryCaseID),
		datastore.Eq("verdict", finalVerdict),
	), datastore.FindOptions{}, &aligned); err != nil {
		return err
	}
	if len(aligned) == 0 {
		return nil
	}
	ids := make([]string, 0, len(aligned))
	for _, v := range aligned {
		ids = append(ids, v.JurorAccountID)
	}
	_, err = ds.Collection(colJuryMembers).UpdateMany(
		ctx,
		datastore.In("accountId", ids),
		datastore.NewMutation().Inc("consensusVotes", int64(1)).Set("updatedAt", s.nowMillis(now)),
	)
	return err
}

// --- 7. Community Notes ---

func (s *ModerationStore) CreateCommunityNote(ctx context.Context, note api.CommunityNote) (api.CommunityNote, error) {
	ds, err := s.store()
	if err != nil {
		return api.CommunityNote{}, err
	}
	now := s.nowMillis(note.CreatedAt)
	id, err := s.newID(now)
	if err != nil {
		return api.CommunityNote{}, err
	}
	doc := communityNoteDoc{
		NoteID:          id,
		TargetType:      note.TargetType,
		TargetRef:       note.TargetRef,
		AuthorAccountID: note.AuthorAccountID,
		AuthorUID:       note.AuthorUID,
		Summary:         note.Summary,
		Classification:  note.Classification,
		Sources:         note.Sources,
		Status:          api.NoteStatusNeedsMoreRatings,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := ds.Collection(colCommunityNotes).InsertOne(ctx, doc); err != nil {
		return api.CommunityNote{}, err
	}
	return toAPICommunityNote(doc), nil
}

func (s *ModerationStore) GetCommunityNote(ctx context.Context, noteID string) (api.CommunityNote, error) {
	ds, err := s.store()
	if err != nil {
		return api.CommunityNote{}, err
	}
	var doc communityNoteDoc
	err = ds.Collection(colCommunityNotes).FindOne(ctx, datastore.Eq("noteId", noteID), datastore.FindOneOptions{}, &doc)
	if err != nil {
		if errors.Is(err, datastore.ErrNotFound) {
			return api.CommunityNote{}, api.ErrNotFound
		}
		return api.CommunityNote{}, err
	}
	return toAPICommunityNote(doc), nil
}

func (s *ModerationStore) ListCommunityNotes(ctx context.Context, targetType, targetRef string, includePending bool) ([]api.CommunityNote, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	statuses := []string{api.NoteStatusHelpful}
	if includePending {
		statuses = append(statuses, api.NoteStatusNeedsMoreRatings)
	}
	var docs []communityNoteDoc
	if err := ds.Collection(colCommunityNotes).Find(ctx, datastore.And(
		datastore.Eq("targetType", targetType),
		datastore.Eq("targetRef", targetRef),
		datastore.In("status", statuses),
	), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("publishedAt"), datastore.Desc("updatedAt")},
		Limit: 50,
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.CommunityNote, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICommunityNote(d))
	}
	return out, nil
}

func (s *ModerationStore) CreateCommunityNoteRating(ctx context.Context, rating api.CommunityNoteRating) (api.CommunityNoteRating, error) {
	ds, err := s.store()
	if err != nil {
		return api.CommunityNoteRating{}, err
	}
	now := s.nowMillis(rating.CreatedAt)
	id, err := s.newID(now)
	if err != nil {
		return api.CommunityNoteRating{}, err
	}
	doc := communityNoteRatingDoc{
		RatingID:       id,
		NoteID:         rating.NoteID,
		RaterAccountID: rating.RaterAccountID,
		Helpfulness:    rating.Helpfulness,
		Tags:           rating.Tags,
		FactorScore:    rating.FactorScore,
		CreatedAt:      now,
	}
	if err := ds.Collection(colCommunityNoteRatings).InsertOne(ctx, doc); err != nil {
		if errors.Is(err, datastore.ErrDuplicateKey) {
			return api.CommunityNoteRating{}, api.ErrAlreadyRated
		}
		return api.CommunityNoteRating{}, err
	}
	return toAPICommunityNoteRating(doc), nil
}

func (s *ModerationStore) ListRatingsForNote(ctx context.Context, noteID string) ([]api.CommunityNoteRating, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	var docs []communityNoteRatingDoc
	if err := ds.Collection(colCommunityNoteRatings).Find(ctx, datastore.Eq("noteId", noteID), datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Asc("createdAt")},
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.CommunityNoteRating, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICommunityNoteRating(d))
	}
	return out, nil
}

func (s *ModerationStore) ListRecentCommunityNoteRatings(ctx context.Context, limit int) ([]api.CommunityNoteRating, error) {
	ds, err := s.store()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 2000
	}
	var docs []communityNoteRatingDoc
	if err := ds.Collection(colCommunityNoteRatings).Find(ctx, datastore.All(), datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("createdAt")},
		Limit: int64(limit),
	}, &docs); err != nil {
		return nil, err
	}
	out := make([]api.CommunityNoteRating, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICommunityNoteRating(d))
	}
	return out, nil
}

func (s *ModerationStore) UpdateCommunityNoteConsensus(ctx context.Context, note api.CommunityNote) (api.CommunityNote, error) {
	ds, err := s.store()
	if err != nil {
		return api.CommunityNote{}, err
	}
	var doc communityNoteDoc
	err = ds.Collection(colCommunityNotes).FindOneAndUpdate(
		ctx,
		datastore.Eq("noteId", note.NoteID),
		datastore.NewMutation().
			Set("status", note.Status).
			Set("totalRaters", note.TotalRaters).
			Set("helpfulCount", note.HelpfulCount).
			Set("somewhatCount", note.SomewhatCount).
			Set("notHelpfulCount", note.NotHelpfulCount).
			Set("totalHelpfulRatio", note.TotalHelpfulRatio).
			Set("groupACount", note.GroupACount).
			Set("groupAHelpfulRatio", note.GroupAHelpfulRatio).
			Set("groupBCount", note.GroupBCount).
			Set("groupBHelpfulRatio", note.GroupBHelpfulRatio).
			Set("publishedAt", note.PublishedAt).
			Set("updatedAt", note.UpdatedAt),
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

// --- 8. Export & Cleanup ---

func (s *ModerationStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	ds, err := s.store()
	if err != nil {
		return api.ExportBundle{}, err
	}
	var bundle api.ExportBundle

	// Reports
	var repDocs []userReportDoc
	if err := ds.Collection(colReports).Find(ctx, datastore.Eq("reporterAccountId", accountID), datastore.FindOptions{}, &repDocs); err == nil {
		for _, d := range repDocs {
			bundle.Reports = append(bundle.Reports, toAPIReport(d))
		}
	}
	// Restrictions
	if restrs, err := s.ListCapabilityRestrictions(ctx, accountID, true, s.nowMillis(0)); err == nil {
		bundle.Restrictions = restrs
	}
	// Credit score & ledger
	if cs, err := s.GetCreditScore(ctx, accountID, 100); err == nil {
		bundle.CreditScore = cs
	}
	var ledDocs []creditLedgerDoc
	if err := ds.Collection(colCreditScoreLedger).Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{}, &ledDocs); err == nil {
		for _, d := range ledDocs {
			bundle.CreditLedger = append(bundle.CreditLedger, toAPICreditLedger(d))
		}
	}
	// Penalty notices
	var penDocs []penaltyNoticeDoc
	if err := ds.Collection(colPenaltyNotices).Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{}, &penDocs); err == nil {
		for _, d := range penDocs {
			bundle.Penalties = append(bundle.Penalties, toAPIPenaltyNotice(d))
		}
	}
	// Appeals
	var appDocs []moderationAppealDoc
	if err := ds.Collection(colAppeals).Find(ctx, datastore.Eq("accountId", accountID), datastore.FindOptions{}, &appDocs); err == nil {
		for _, d := range appDocs {
			bundle.Appeals = append(bundle.Appeals, toAPIAppeal(d))
		}
	}
	// Jury member & votes
	if m, found, err := s.GetJuryMember(ctx, accountID); err == nil && found {
		bundle.JuryMember = &m
	}
	var voteDocs []juryVoteDoc
	if err := ds.Collection(colJuryVotes).Find(ctx, datastore.Eq("jurorAccountId", accountID), datastore.FindOptions{}, &voteDocs); err == nil {
		for _, d := range voteDocs {
			bundle.JuryVotes = append(bundle.JuryVotes, toAPIJuryVote(d))
		}
	}
	// Community notes & ratings
	var noteDocs []communityNoteDoc
	if err := ds.Collection(colCommunityNotes).Find(ctx, datastore.Eq("authorAccountId", accountID), datastore.FindOptions{}, &noteDocs); err == nil {
		for _, d := range noteDocs {
			bundle.Notes = append(bundle.Notes, toAPICommunityNote(d))
		}
	}
	var ratingDocs []communityNoteRatingDoc
	if err := ds.Collection(colCommunityNoteRatings).Find(ctx, datastore.Eq("raterAccountId", accountID), datastore.FindOptions{}, &ratingDocs); err == nil {
		for _, d := range ratingDocs {
			bundle.NoteRatings = append(bundle.NoteRatings, toAPICommunityNoteRating(d))
		}
	}
	return bundle, nil
}

func (s *ModerationStore) CleanupAccountData(ctx context.Context, accountID string) error {
	ds, err := s.store()
	if err != nil {
		return err
	}
	anon := "anonymized"
	if _, err := ds.Collection(colReports).UpdateMany(ctx, datastore.Eq("reporterAccountId", accountID), datastore.NewMutation().Set("reporterAccountId", anon).Set("reporterUid", int64(0)).Set("description", "")); err != nil {
		return err
	}
	if _, err := ds.Collection(colCapabilityRestrictions).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	if _, err := ds.Collection(colCreditScores).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	if _, err := ds.Collection(colCreditScoreLedger).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	if _, err := ds.Collection(colPenaltyNotices).UpdateMany(ctx, datastore.Eq("accountId", accountID), datastore.NewMutation().Set("accountId", anon).Set("uid", int64(0))); err != nil {
		return err
	}
	if _, err := ds.Collection(colAppeals).UpdateMany(ctx, datastore.Eq("accountId", accountID), datastore.NewMutation().Set("accountId", anon).Set("uid", int64(0)).Set("statement", "").Set("evidenceAssetKeys", []string{})); err != nil {
		return err
	}
	if _, err := ds.Collection(colJuryMembers).DeleteMany(ctx, datastore.Eq("accountId", accountID)); err != nil {
		return err
	}
	if _, err := ds.Collection(colJuryVotes).UpdateMany(ctx, datastore.Eq("jurorAccountId", accountID), datastore.NewMutation().Set("jurorAccountId", anon)); err != nil {
		return err
	}
	if _, err := ds.Collection(colCommunityNotes).UpdateMany(ctx, datastore.Eq("authorAccountId", accountID), datastore.NewMutation().Set("authorAccountId", anon).Set("authorUid", int64(0))); err != nil {
		return err
	}
	if _, err := ds.Collection(colCommunityNoteRatings).UpdateMany(ctx, datastore.Eq("raterAccountId", accountID), datastore.NewMutation().Set("raterAccountId", anon)); err != nil {
		return err
	}
	if s.capCache != nil {
		for _, capName := range api.AllCapabilities() {
			s.capCache.Delete(capCacheKey(accountID, capName))
		}
	}
	return nil
}
