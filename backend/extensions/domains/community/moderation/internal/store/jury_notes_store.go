package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// --- 6. Discipline Jury ---

func (s *ModerationStore) UpsertJuryMember(ctx context.Context, m api.JuryMember) (api.JuryMember, error) {
	db, err := s.database()
	if err != nil {
		return api.JuryMember{}, err
	}
	now := s.nowMillis(m.UpdatedAt)
	var doc juryMemberDoc
	err = s.primaryCol(db, colJuryMembers).FindOneAndUpdate(
		ctx,
		bson.M{"accountId": m.AccountID},
		bson.M{
			"$set": bson.M{
				"uid":       m.UID,
				"status":    m.Status,
				"updatedAt": now,
			},
			"$setOnInsert": bson.M{
				"accountId":      m.AccountID,
				"totalVotes":     int64(0),
				"consensusVotes": int64(0),
				"joinedAt":       now,
			},
		},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&doc)
	if err != nil {
		return api.JuryMember{}, err
	}
	return toAPIJuryMember(doc), nil
}

func (s *ModerationStore) GetJuryMember(ctx context.Context, accountID string) (api.JuryMember, bool, error) {
	db, err := s.database()
	if err != nil {
		return api.JuryMember{}, false, err
	}
	var doc juryMemberDoc
	err = s.readCol(db, colJuryMembers).FindOne(ctx, bson.M{"accountId": accountID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.JuryMember{}, false, nil
	}
	if err != nil {
		return api.JuryMember{}, false, err
	}
	return toAPIJuryMember(doc), true, nil
}

func (s *ModerationStore) CreateJuryCase(ctx context.Context, jc api.JuryCase) (api.JuryCase, error) {
	db, err := s.database()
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
	if _, err := s.primaryCol(db, colJuryCases).InsertOne(ctx, doc); err != nil {
		return api.JuryCase{}, err
	}
	return toAPIJuryCase(doc), nil
}

func (s *ModerationStore) GetJuryCase(ctx context.Context, juryCaseID string) (api.JuryCase, error) {
	db, err := s.database()
	if err != nil {
		return api.JuryCase{}, err
	}
	var doc juryCaseDoc
	err = s.primaryCol(db, colJuryCases).FindOne(ctx, bson.M{"juryCaseId": juryCaseID}).Decode(&doc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.JuryCase{}, api.ErrNotFound
		}
		return api.JuryCase{}, err
	}
	return toAPIJuryCase(doc), nil
}

func (s *ModerationStore) ListOpenJuryCasesForJuror(ctx context.Context, jurorAccountID string, limit int) ([]api.JuryCase, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 32
	}
	// Exclude cases this juror already voted on.
	voteCur, err := s.readCol(db, colJuryVotes).Find(
		ctx,
		bson.M{"jurorAccountId": jurorAccountID},
		options.Find().SetProjection(bson.M{"juryCaseId": 1}),
	)
	if err != nil {
		return nil, err
	}
	defer closeCursor(ctx, voteCur)
	var votes []struct {
		JuryCaseID string `bson:"juryCaseId"`
	}
	if err := voteCur.All(ctx, &votes); err != nil {
		return nil, err
	}
	votedIDs := make([]string, 0, len(votes))
	for _, v := range votes {
		votedIDs = append(votedIDs, v.JuryCaseID)
	}

	filter := bson.M{
		"status":             api.JuryCaseOpen,
		"subjectAccountId":   bson.M{"$ne": jurorAccountID},
		"reporterAccountIds": bson.M{"$nin": []string{jurorAccountID}},
	}
	if len(votedIDs) > 0 {
		filter["juryCaseId"] = bson.M{"$nin": votedIDs}
	}

	cur, err := s.readCol(db, colJuryCases).Find(
		ctx,
		filter,
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: 1}}).SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer closeCursor(ctx, cur)
	var docs []juryCaseDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.JuryCase, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPIJuryCase(d))
	}
	return out, nil
}

func (s *ModerationStore) RecordJuryVote(ctx context.Context, vote api.JuryVote) (api.JuryVote, api.JuryCase, error) {
	db, err := s.database()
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
		votesCol := s.primaryCol(db, colJuryVotes)
		casesCol := s.primaryCol(db, colJuryCases)
		membersCol := s.primaryCol(db, colJuryMembers)

		vDoc := juryVoteDoc{
			VoteID:         voteID,
			JuryCaseID:     vote.JuryCaseID,
			JurorAccountID: vote.JurorAccountID,
			Verdict:        vote.Verdict,
			ReasonTag:      vote.ReasonTag,
			CreatedAt:      now,
		}
		if _, insErr := votesCol.InsertOne(tx, vDoc); insErr != nil {
			if mongo.IsDuplicateKeyError(insErr) {
				return api.ErrAlreadyVoted
			}
			return insErr
		}

		inc := bson.M{"totalVotes": 1}
		switch vote.Verdict {
		case api.JuryVerdictViolation:
			inc["violationVotes"] = 1
		case api.JuryVerdictNoViolation:
			inc["noViolationVotes"] = 1
		case api.JuryVerdictAbstain:
			inc["abstainVotes"] = 1
		}

		var cDoc juryCaseDoc
		updErr := casesCol.FindOneAndUpdate(
			tx,
			bson.M{"juryCaseId": vote.JuryCaseID, "status": api.JuryCaseOpen},
			bson.M{"$inc": inc},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&cDoc)
		if updErr != nil {
			if errors.Is(updErr, mongo.ErrNoDocuments) {
				return api.ErrInvalidState
			}
			return updErr
		}

		_, _ = membersCol.UpdateOne(
			tx,
			bson.M{"accountId": vote.JurorAccountID},
			bson.M{"$inc": bson.M{"totalVotes": 1}, "$set": bson.M{"updatedAt": now}},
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
	db, err := s.database()
	if err != nil {
		return api.JuryCase{}, false, err
	}
	now = s.nowMillis(now)
	var doc juryCaseDoc
	err = s.primaryCol(db, colJuryCases).FindOneAndUpdate(
		ctx,
		bson.M{"juryCaseId": juryCaseID, "status": api.JuryCaseOpen},
		bson.M{
			"$set": bson.M{
				"status":       api.JuryCaseSettled,
				"finalVerdict": finalVerdict,
				"settledAt":    now,
			},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return api.JuryCase{}, false, nil
	}
	if err != nil {
		return api.JuryCase{}, false, err
	}
	return toAPIJuryCase(doc), true, nil
}

func (s *ModerationStore) RecordJurorConsensusOutcome(ctx context.Context, juryCaseID, finalVerdict string, now int64) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	if finalVerdict != api.JuryVerdictViolation && finalVerdict != api.JuryVerdictNoViolation {
		return nil
	}
	cur, err := s.readCol(db, colJuryVotes).Find(ctx, bson.M{
		"juryCaseId": juryCaseID,
		"verdict":    finalVerdict,
	})
	if err != nil {
		return err
	}
	defer closeCursor(ctx, cur)
	var aligned []juryVoteDoc
	if err := cur.All(ctx, &aligned); err != nil {
		return err
	}
	if len(aligned) == 0 {
		return nil
	}
	ids := make([]string, 0, len(aligned))
	for _, v := range aligned {
		ids = append(ids, v.JurorAccountID)
	}
	_, err = s.primaryCol(db, colJuryMembers).UpdateMany(
		ctx,
		bson.M{"accountId": bson.M{"$in": ids}},
		bson.M{"$inc": bson.M{"consensusVotes": 1}, "$set": bson.M{"updatedAt": s.nowMillis(now)}},
	)
	return err
}

// --- 7. Community Notes ---

func (s *ModerationStore) CreateCommunityNote(ctx context.Context, note api.CommunityNote) (api.CommunityNote, error) {
	db, err := s.database()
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
	if _, err := s.primaryCol(db, colCommunityNotes).InsertOne(ctx, doc); err != nil {
		return api.CommunityNote{}, err
	}
	return toAPICommunityNote(doc), nil
}

func (s *ModerationStore) GetCommunityNote(ctx context.Context, noteID string) (api.CommunityNote, error) {
	db, err := s.database()
	if err != nil {
		return api.CommunityNote{}, err
	}
	var doc communityNoteDoc
	err = s.primaryCol(db, colCommunityNotes).FindOne(ctx, bson.M{"noteId": noteID}).Decode(&doc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.CommunityNote{}, api.ErrNotFound
		}
		return api.CommunityNote{}, err
	}
	return toAPICommunityNote(doc), nil
}

func (s *ModerationStore) ListCommunityNotes(ctx context.Context, targetType, targetRef string, includePending bool) ([]api.CommunityNote, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	statuses := []string{api.NoteStatusHelpful}
	if includePending {
		statuses = append(statuses, api.NoteStatusNeedsMoreRatings)
	}
	cur, err := s.readCol(db, colCommunityNotes).Find(
		ctx,
		bson.M{
			"targetType": targetType,
			"targetRef":  targetRef,
			"status":     bson.M{"$in": statuses},
		},
		options.Find().SetSort(bson.D{{Key: "publishedAt", Value: -1}, {Key: "updatedAt", Value: -1}}).SetLimit(50),
	)
	if err != nil {
		return nil, err
	}
	defer closeCursor(ctx, cur)
	var docs []communityNoteDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.CommunityNote, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICommunityNote(d))
	}
	return out, nil
}

func (s *ModerationStore) CreateCommunityNoteRating(ctx context.Context, rating api.CommunityNoteRating) (api.CommunityNoteRating, error) {
	db, err := s.database()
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
	if _, err := s.primaryCol(db, colCommunityNoteRatings).InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return api.CommunityNoteRating{}, api.ErrAlreadyRated
		}
		return api.CommunityNoteRating{}, err
	}
	return toAPICommunityNoteRating(doc), nil
}

func (s *ModerationStore) ListRatingsForNote(ctx context.Context, noteID string) ([]api.CommunityNoteRating, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	cur, err := s.primaryCol(db, colCommunityNoteRatings).Find(
		ctx,
		bson.M{"noteId": noteID},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}
	defer closeCursor(ctx, cur)
	var docs []communityNoteRatingDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.CommunityNoteRating, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICommunityNoteRating(d))
	}
	return out, nil
}

func (s *ModerationStore) ListRecentCommunityNoteRatings(ctx context.Context, limit int) ([]api.CommunityNoteRating, error) {
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 2000
	}
	cur, err := s.readCol(db, colCommunityNoteRatings).Find(
		ctx,
		bson.M{},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer closeCursor(ctx, cur)
	var docs []communityNoteRatingDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]api.CommunityNoteRating, 0, len(docs))
	for _, d := range docs {
		out = append(out, toAPICommunityNoteRating(d))
	}
	return out, nil
}

func (s *ModerationStore) UpdateCommunityNoteConsensus(ctx context.Context, note api.CommunityNote) (api.CommunityNote, error) {
	db, err := s.database()
	if err != nil {
		return api.CommunityNote{}, err
	}
	var doc communityNoteDoc
	err = s.primaryCol(db, colCommunityNotes).FindOneAndUpdate(
		ctx,
		bson.M{"noteId": note.NoteID},
		bson.M{
			"$set": bson.M{
				"status":             note.Status,
				"totalRaters":        note.TotalRaters,
				"helpfulCount":       note.HelpfulCount,
				"somewhatCount":      note.SomewhatCount,
				"notHelpfulCount":    note.NotHelpfulCount,
				"totalHelpfulRatio":  note.TotalHelpfulRatio,
				"groupACount":        note.GroupACount,
				"groupAHelpfulRatio": note.GroupAHelpfulRatio,
				"groupBCount":        note.GroupBCount,
				"groupBHelpfulRatio": note.GroupBHelpfulRatio,
				"publishedAt":        note.PublishedAt,
				"updatedAt":          note.UpdatedAt,
			},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&doc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return api.CommunityNote{}, api.ErrNotFound
		}
		return api.CommunityNote{}, err
	}
	return toAPICommunityNote(doc), nil
}

// --- 8. Export & Cleanup ---

func (s *ModerationStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	db, err := s.database()
	if err != nil {
		return api.ExportBundle{}, err
	}
	var bundle api.ExportBundle

	// Reports
	if cur, err := s.readCol(db, colReports).Find(ctx, bson.M{"reporterAccountId": accountID}); err == nil {
		var docs []userReportDoc
		if err := cur.All(ctx, &docs); err == nil {
			for _, d := range docs {
				bundle.Reports = append(bundle.Reports, toAPIReport(d))
			}
		}
		closeCursor(ctx, cur)
	}
	// Restrictions
	if restrs, err := s.ListCapabilityRestrictions(ctx, accountID, true, s.nowMillis(0)); err == nil {
		bundle.Restrictions = restrs
	}
	// Credit score & ledger
	if cs, err := s.GetCreditScore(ctx, accountID, 100); err == nil {
		bundle.CreditScore = cs
	}
	if cur, err := s.readCol(db, colCreditScoreLedger).Find(ctx, bson.M{"accountId": accountID}); err == nil {
		var docs []creditLedgerDoc
		if err := cur.All(ctx, &docs); err == nil {
			for _, d := range docs {
				bundle.CreditLedger = append(bundle.CreditLedger, toAPICreditLedger(d))
			}
		}
		closeCursor(ctx, cur)
	}
	// Penalty notices
	if cur, err := s.readCol(db, colPenaltyNotices).Find(ctx, bson.M{"accountId": accountID}); err == nil {
		var docs []penaltyNoticeDoc
		if err := cur.All(ctx, &docs); err == nil {
			for _, d := range docs {
				bundle.Penalties = append(bundle.Penalties, toAPIPenaltyNotice(d))
			}
		}
		closeCursor(ctx, cur)
	}
	// Appeals
	if cur, err := s.readCol(db, colAppeals).Find(ctx, bson.M{"accountId": accountID}); err == nil {
		var docs []moderationAppealDoc
		if err := cur.All(ctx, &docs); err == nil {
			for _, d := range docs {
				bundle.Appeals = append(bundle.Appeals, toAPIAppeal(d))
			}
		}
		closeCursor(ctx, cur)
	}
	// Jury member & votes
	if m, found, err := s.GetJuryMember(ctx, accountID); err == nil && found {
		bundle.JuryMember = &m
	}
	if cur, err := s.readCol(db, colJuryVotes).Find(ctx, bson.M{"jurorAccountId": accountID}); err == nil {
		var docs []juryVoteDoc
		if err := cur.All(ctx, &docs); err == nil {
			for _, d := range docs {
				bundle.JuryVotes = append(bundle.JuryVotes, toAPIJuryVote(d))
			}
		}
		closeCursor(ctx, cur)
	}
	// Community notes & ratings
	if cur, err := s.readCol(db, colCommunityNotes).Find(ctx, bson.M{"authorAccountId": accountID}); err == nil {
		var docs []communityNoteDoc
		if err := cur.All(ctx, &docs); err == nil {
			for _, d := range docs {
				bundle.Notes = append(bundle.Notes, toAPICommunityNote(d))
			}
		}
		closeCursor(ctx, cur)
	}
	if cur, err := s.readCol(db, colCommunityNoteRatings).Find(ctx, bson.M{"raterAccountId": accountID}); err == nil {
		var docs []communityNoteRatingDoc
		if err := cur.All(ctx, &docs); err == nil {
			for _, d := range docs {
				bundle.NoteRatings = append(bundle.NoteRatings, toAPICommunityNoteRating(d))
			}
		}
		closeCursor(ctx, cur)
	}
	return bundle, nil
}

func (s *ModerationStore) CleanupAccountData(ctx context.Context, accountID string) error {
	db, err := s.database()
	if err != nil {
		return err
	}
	anon := "anonymized"
	if _, err := s.primaryCol(db, colReports).UpdateMany(ctx, bson.M{"reporterAccountId": accountID}, bson.M{"$set": bson.M{"reporterAccountId": anon, "reporterUid": int64(0), "description": ""}}); err != nil {
		return err
	}
	if _, err := s.primaryCol(db, colCapabilityRestrictions).DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	if _, err := s.primaryCol(db, colCreditScores).DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	if _, err := s.primaryCol(db, colCreditScoreLedger).DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	if _, err := s.primaryCol(db, colPenaltyNotices).UpdateMany(ctx, bson.M{"accountId": accountID}, bson.M{"$set": bson.M{"accountId": anon, "uid": int64(0)}}); err != nil {
		return err
	}
	if _, err := s.primaryCol(db, colAppeals).UpdateMany(ctx, bson.M{"accountId": accountID}, bson.M{"$set": bson.M{"accountId": anon, "uid": int64(0), "statement": "", "evidenceAssetKeys": []string{}}}); err != nil {
		return err
	}
	if _, err := s.primaryCol(db, colJuryMembers).DeleteMany(ctx, bson.M{"accountId": accountID}); err != nil {
		return err
	}
	if _, err := s.primaryCol(db, colJuryVotes).UpdateMany(ctx, bson.M{"jurorAccountId": accountID}, bson.M{"$set": bson.M{"jurorAccountId": anon}}); err != nil {
		return err
	}
	if _, err := s.primaryCol(db, colCommunityNotes).UpdateMany(ctx, bson.M{"authorAccountId": accountID}, bson.M{"$set": bson.M{"authorAccountId": anon, "authorUid": int64(0)}}); err != nil {
		return err
	}
	if _, err := s.primaryCol(db, colCommunityNoteRatings).UpdateMany(ctx, bson.M{"raterAccountId": accountID}, bson.M{"$set": bson.M{"raterAccountId": anon}}); err != nil {
		return err
	}
	if s.capCache != nil {
		for _, capName := range api.AllCapabilities() {
			s.capCache.Delete(capCacheKey(accountID, capName))
		}
	}
	return nil
}
