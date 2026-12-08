package store

import (
	"context"
	"errors"
	"slices"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/ranking"
)

// ClaimBounty selects the first local decision. Competing jobs resume that snapshot.
func (s *QAStore) ClaimBounty(ctx context.Context, id string, decision api.BountyDecision) (api.Question, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.Question{}, err
	}
	var q api.Question
	err = ds.WithinTx(ctx, func(tx context.Context) error {
		var err error
		q, err = s.GetQuestion(tx, id)
		if err != nil {
			return err
		}
		if q.BountyStatus != api.BountyStatusHeld || q.BountyDecision.Key != "" {
			return nil
		}
		if q.Status == api.QuestionStatusDeleted {
			decision = api.BountyDecision{Key: api.BountyRefundIdempotencyKey(id)}
		}
		if decision.Key == api.BountyAcceptIdempotencyKey(id) {
			if q.Status != api.QuestionStatusOpen || q.AcceptedAnswerID != "" || len(decision.Payouts) != 1 {
				return api.ErrQuestionClosed
			}
			p := decision.Payouts[0]
			a, err := s.GetAnswer(tx, p.AnswerID)
			if err != nil {
				return err
			}
			if a.QuestionID != id || a.Status != api.AnswerStatusActive || a.AuthorAccountID != p.RecipientAccountID || a.AuthorAccountID == q.AuthorAccountID {
				return api.ErrAnswerNotFound
			}
		}
		var doc questionDoc
		err = ds.Collection(questionsCollection).FindOneAndUpdate(tx,
			datastore.And(datastore.Eq("questionId", id), datastore.Eq("status", q.Status),
				datastore.Eq("bountyStatus", api.BountyStatusHeld), datastore.Exists("bountyDecisionKey", false)),
			datastore.NewMutation().Set("bountyDecisionKey", decision.Key).Set("bountyDecisionPayouts", toBountyPayoutDocs(decision.Payouts)),
			datastore.FindOneAndUpdateOptions{ReturnAfter: true}, &doc)
		if errors.Is(err, datastore.ErrNotFound) {
			return api.ErrBountyAlreadySettled
		}
		if err != nil {
			return err
		}
		q = toQuestion(doc)
		return nil
	})
	return q, err
}

// FindBountyAnswer maps a legacy payment to the latest answer already present at settlement.
func (s *QAStore) FindBountyAnswer(ctx context.Context, id, accountID string, at int64) (api.Answer, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.Answer{}, err
	}
	var doc answerDoc
	err = ds.Collection(answersCollection).FindOne(ctx, datastore.And(datastore.Eq("questionId", id),
		datastore.Eq("authorAccountId", accountID), datastore.Lte("createdAt", at)),
		datastore.FindOneOptions{Sort: []datastore.SortField{datastore.Desc("createdAt"), datastore.Desc("answerId")}}, &doc)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.Answer{}, api.ErrAnswerNotFound
	}
	return toAnswer(doc), err
}

// ProjectBounty repairs the question and both answer flags in a single QA transaction.
// Retries bounded CAS conflicts (e.g. PostgreSQL READ COMMITTED concurrent projections)
// so converging writers never surface raw datastore.ErrNotFound.
func (s *QAStore) ProjectBounty(ctx context.Context, in api.BountySettlement) (api.Question, bool, error) {
	ds, err := s.requireStore()
	if err != nil {
		return api.Question{}, false, err
	}
	errCASRetry := errors.New("qa: project bounty cas retry")
	var q api.Question
	var changed bool
	for attempt := 0; attempt < 4; attempt++ {
		err = ds.WithinTx(ctx, func(tx context.Context) error {
			changed = false
			var err error
			q, err = s.GetQuestion(tx, in.QuestionID)
			if err != nil {
				return err
			}
			winner := q.AcceptedAnswerID
			if in.Status == api.BountyStatusSettledAccepted {
				if len(in.Payouts) != 1 {
					return api.ErrBountyAlreadySettled
				}
				winner = in.Payouts[0].AnswerID
			}
			if q.BountyStatus == in.Status && q.BountyDecision.Key == "" && q.AcceptedAnswerID == winner && slices.Equal(q.BountyPayouts, in.Payouts) {
				return nil
			}
			mut := datastore.NewMutation().Set("bountyStatus", in.Status).Set("bountyPayouts", toBountyPayoutDocs(in.Payouts)).
				Unset("bountyDecisionKey").Unset("bountyDecisionPayouts").Set("updatedAt", max(in.Now, q.UpdatedAt))
			if in.Status == api.BountyStatusSettledAccepted {
				for _, id := range []string{q.AcceptedAnswerID, winner} {
					if id == "" {
						continue
					}
					a, err := s.GetAnswer(tx, id)
					if errors.Is(err, api.ErrAnswerNotFound) && id != winner {
						continue
					}
					if err != nil {
						return err
					}
					accepted := id == winner
					authorMatches := a.AuthorAccountID == in.Payouts[0].RecipientAccountID || a.AuthorAccountID == "deleted-account"
					if a.QuestionID != q.QuestionID || (accepted && !authorMatches) {
						return api.ErrAnswerNotFound
					}
					if a.Accepted != accepted {
						_, err = ds.Collection(answersCollection).UpdateOne(tx, datastore.Eq("answerId", id),
							datastore.NewMutation().Set("accepted", accepted).Set("weightedScore", ranking.WeightedAnswerScore(a.Upvotes, a.Downvotes, accepted)).
								Set("updatedAt", max(in.Now, a.UpdatedAt)), false)
						if err != nil {
							return err
						}
					}
				}
				mut = mut.Set("acceptedAnswerId", winner)
				if q.Status == api.QuestionStatusDeleted {
					mut = mut.Set("priorStatus", api.QuestionStatusResolved)
				} else {
					mut = mut.Set("status", api.QuestionStatusResolved)
				}
			}
			var doc questionDoc
			err = ds.Collection(questionsCollection).FindOneAndUpdate(tx, datastore.And(datastore.Eq("questionId", q.QuestionID),
				datastore.Eq("status", q.Status), datastore.Eq("bountyStatus", q.BountyStatus)), mut,
				datastore.FindOneAndUpdateOptions{ReturnAfter: true}, &doc)
			if errors.Is(err, datastore.ErrNotFound) {
				return errCASRetry
			}
			if err != nil {
				return err
			}
			q = toQuestion(doc)
			changed = true
			return nil
		})
		if !errors.Is(err, errCASRetry) {
			break
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return api.Question{}, false, ctxErr
		}
	}
	if errors.Is(err, errCASRetry) {
		return api.Question{}, false, api.ErrConflict
	}
	if err != nil {
		return api.Question{}, false, err
	}
	return q, changed, nil
}

func (s *QAStore) BountyAuditCursor(ctx context.Context) (string, error) {
	ds, err := s.requireStore()
	if err != nil {
		return "", err
	}
	var row struct {
		AfterID string `store:"afterId"`
	}
	err = ds.Collection(bountyAuditCollection).FindOne(ctx, datastore.Eq("_id", "escrow"), datastore.FindOneOptions{}, &row)
	if errors.Is(err, datastore.ErrNotFound) {
		return "", nil
	}
	return row.AfterID, err
}

func (s *QAStore) SetBountyAuditCursor(ctx context.Context, afterID string) error {
	ds, err := s.requireStore()
	if err != nil {
		return err
	}
	if afterID == "" {
		_, err = ds.Collection(bountyAuditCollection).DeleteOne(ctx, datastore.Eq("_id", "escrow"))
		return err
	}
	_, err = ds.Collection(bountyAuditCollection).UpdateOne(ctx, datastore.Eq("_id", "escrow"), datastore.NewMutation().Set("afterId", afterID), true)
	return err
}
