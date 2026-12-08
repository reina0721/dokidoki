// Package bounty orchestrates single-leaf atomic Q&A writes paired with
// cross-leaf growth.escrow@1 Saga holds, acceptance settlements, timeout
// largest-remainder proportional auto-splits, zero-eligible refunds/treasury
// sweeps, delayed job scheduling, and notifications.
package bounty

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/ports"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/ranking"
)

const (
	sweepBatchSize  = 100
	sweepMaxBatches = 10
	jobMaxAttempts  = 5
)

// Engine coordinates bounty escrow lifecycle across qa.store, growth.escrow@1,
// jobs.enqueuer@1, and notifications.inbox@1.
type Engine struct {
	Store         api.Store
	RuntimeCfg    runtimecfg.Reader
	Escrow        ports.CoinEscrow
	Jobs          jobs.Enqueuer
	Notifications ports.NotificationInbox
	Clock         clock.Source
}

// ExpireResult summarizes the outcome of processing one expired bounty question.
type ExpireResult struct {
	QuestionID string
	Skipped    bool
	Outcome    string
	Payouts    []api.BountyPayoutRecord
}

// SweepStats summarizes one periodic sweep of expired held bounties.
type SweepStats struct {
	Scanned  int
	Settled  int
	Refunded int
	Skipped  int
	Failed   int
}

func (e Engine) nowMillis(explicit int64) int64 {
	if explicit > 0 {
		return explicit
	}
	return clock.Now(e.Clock).UnixMilli()
}

func isInsufficientCoinsErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, api.ErrInsufficientCoins) {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "insufficient")
}

func isAlreadySettledErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, api.ErrBountyAlreadySettled) {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "already settled")
}

// CreateQuestion creates a question, atomically holding escrow and scheduling
// the delayed expiry job when bountyCoins > 0. If question persistence fails
// after escrow hold, the hold is immediately refunded as Saga compensation.
func (e Engine) CreateQuestion(ctx context.Context, in api.CreateQuestionInput, bountyTTLHours int) (api.Question, error) {
	if e.Store == nil {
		return api.Question{}, api.ErrStorageUnavailable
	}
	now := e.nowMillis(in.Now)
	in.Now = now

	if in.BountyCoins <= 0 {
		in.BountyCoins = 0
		in.BountyEscrowID = ""
		in.BountyStatus = api.BountyStatusNone
		in.BountyExpiresAt = 0
		return e.Store.CreateQuestion(ctx, in)
	}

	if e.Escrow == nil {
		return api.Question{}, api.ErrEscrowUnavailable
	}

	qid := strings.TrimSpace(in.QuestionID)
	if qid == "" {
		var err error
		qid, err = e.Store.NewID(now)
		if err != nil {
			return api.Question{}, err
		}
	}
	escrowID := api.BountyEscrowID(qid)
	expiresAt := now + int64(bountyTTLHours)*int64(time.Hour/time.Millisecond)

	if _, err := e.Escrow.Hold(ctx, ports.EscrowHoldInput{
		EscrowID:       escrowID,
		PayerAccountID: in.AuthorAccountID,
		Amount:         in.BountyCoins,
		Reason:         api.CoinReasonBounty,
		RefKind:        api.TargetKindQuestion,
		RefID:          qid,
		IdempotencyKey: api.BountyHoldIdempotencyKey(qid),
		Now:            now,
	}); err != nil {
		if isInsufficientCoinsErr(err) {
			return api.Question{}, api.ErrInsufficientCoins
		}
		return api.Question{}, err
	}

	in.QuestionID = qid
	in.BountyEscrowID = escrowID
	in.BountyStatus = api.BountyStatusHeld
	in.BountyExpiresAt = expiresAt

	created, err := e.Store.CreateQuestion(ctx, in)
	if err != nil {
		// Compensating Saga refund: release held coins so failed creation never leaks balance.
		_, _ = e.Escrow.Refund(ctx, ports.EscrowRefundInput{
			EscrowID:       escrowID,
			IdempotencyKey: api.BountyCompensateIdempotencyKey(qid),
			Now:            now,
		})
		return api.Question{}, err
	}

	if e.Jobs != nil {
		payload, mErr := json.Marshal(map[string]any{"questionId": created.QuestionID})
		if mErr == nil {
			// Best-effort delayed job enqueue; the 5-minute periodic sweep guarantees eventual settlement.
			_, _ = e.Jobs.Enqueue(ctx, jobs.Request{
				Queue:       jobs.QueueGeneral,
				Kind:        api.JobKindBountyExpire,
				DedupeKey:   api.BountyExpireDedupeKey(created.QuestionID),
				Payload:     payload,
				RunAt:       time.UnixMilli(expiresAt),
				MaxAttempts: jobMaxAttempts,
			})
		}
	}

	return created, nil
}

// AcceptAnswer accepts a non-deleted, non-self answer on an open question,
// atomically settling any held bounty escrow to the answer author and canceling
// the pending delayed expiry job.
func (e Engine) AcceptAnswer(ctx context.Context, question api.Question, answer api.Answer, now int64) (api.Question, api.Answer, error) {
	if e.Store == nil {
		return api.Question{}, api.Answer{}, api.ErrStorageUnavailable
	}
	if question.AcceptedAnswerID != "" || question.Status == api.QuestionStatusResolved {
		return api.Question{}, api.Answer{}, api.ErrQuestionAlreadyResolved
	}
	if question.Status != api.QuestionStatusOpen {
		return api.Question{}, api.Answer{}, api.ErrQuestionClosed
	}
	if answer.Status != api.AnswerStatusActive || answer.QuestionID != question.QuestionID {
		return api.Question{}, api.Answer{}, api.ErrAnswerNotFound
	}
	if answer.AuthorAccountID == question.AuthorAccountID {
		return api.Question{}, api.Answer{}, api.ErrCannotAcceptOwnAnswer
	}

	ts := e.nowMillis(now)
	var bountyStatus string
	var payouts []api.BountyPayoutRecord

	if question.BountyStatus == api.BountyStatusHeld && question.BountyCoins > 0 {
		if e.Escrow == nil {
			return api.Question{}, api.Answer{}, api.ErrEscrowUnavailable
		}
		escrowID := question.BountyEscrowID
		if escrowID == "" {
			escrowID = api.BountyEscrowID(question.QuestionID)
		}
		if _, err := e.Escrow.Settle(ctx, ports.EscrowSettleInput{
			EscrowID: escrowID,
			Payouts: []ports.EscrowPayout{
				{
					RecipientAccountID: answer.AuthorAccountID,
					Amount:             question.BountyCoins,
				},
			},
			IdempotencyKey: api.BountyAcceptIdempotencyKey(question.QuestionID),
			Now:            ts,
		}); err != nil {
			if isAlreadySettledErr(err) {
				return api.Question{}, api.Answer{}, api.ErrBountyAlreadySettled
			}
			return api.Question{}, api.Answer{}, err
		}
		bountyStatus = api.BountyStatusSettledAccepted
		payouts = []api.BountyPayoutRecord{
			{
				AnswerID:           answer.AnswerID,
				RecipientAccountID: answer.AuthorAccountID,
				RecipientUID:       answer.AuthorUID,
				Amount:             question.BountyCoins,
				NetVotes:           answer.NetVotes,
				SettledAt:          ts,
			},
		}
	}

	updatedQ, updatedA, err := e.Store.AcceptAnswer(ctx, api.AcceptAnswerInput{
		QuestionID:    question.QuestionID,
		AnswerID:      answer.AnswerID,
		BountyStatus:  bountyStatus,
		BountyPayouts: payouts,
		Now:           ts,
	})
	if err != nil {
		return api.Question{}, api.Answer{}, err
	}

	if question.BountyStatus == api.BountyStatusHeld && e.Jobs != nil {
		// Best-effort cancellation of pending expiry job; worker also re-checks DB state atomically.
		_ = e.Jobs.CancelByDedupe(ctx, api.BountyExpireDedupeKey(question.QuestionID))
	}

	if e.Notifications != nil && answer.AuthorAccountID != "" {
		summary := "Answer accepted"
		if question.BountyCoins > 0 && bountyStatus == api.BountyStatusSettledAccepted {
			summary = "Bounty awarded: " + strconv.FormatInt(question.BountyCoins, 10)
		}
		// Notification delivery is best-effort and must not roll back settled acceptance.
		_ = e.Notifications.Notify(ctx, ports.NoticeEvent{
			RecipientAccountID: answer.AuthorAccountID,
			Category:           "system",
			EventType:          "system_notice",
			ActorAccountID:     question.AuthorAccountID,
			ActorUID:           question.AuthorUID,
			TargetKind:         api.TargetKindAnswer,
			TargetID:           answer.AnswerID,
			Title:              question.Title,
			Summary:            summary,
			LinkPath:           "/questions/" + question.QuestionID + "#answer-" + answer.AnswerID,
			Priority:           "normal",
		})
	}

	return updatedQ, updatedA, nil
}

// ExpireQuestionBounty settles an expired held bounty proportionally among
// eligible answers (non-deleted, non-collapsed, non-self, netVotes > 0) using
// exact largest-remainder allocation, or applies the configured zero-eligible
// policy ("refund" or "treasury") when none qualify.
func (e Engine) ExpireQuestionBounty(ctx context.Context, questionID string) (ExpireResult, error) {
	if e.Store == nil {
		return ExpireResult{}, api.ErrStorageUnavailable
	}
	qid := strings.TrimSpace(questionID)
	if qid == "" {
		return ExpireResult{Skipped: true}, nil
	}

	question, err := e.Store.GetQuestion(ctx, qid)
	if errors.Is(err, api.ErrQuestionNotFound) {
		return ExpireResult{QuestionID: qid, Skipped: true}, nil
	}
	if err != nil {
		return ExpireResult{}, err
	}

	now := e.nowMillis(0)
	if question.Status == api.QuestionStatusDeleted ||
		question.AcceptedAnswerID != "" ||
		question.BountyStatus != api.BountyStatusHeld ||
		question.BountyCoins <= 0 ||
		(question.BountyExpiresAt > 0 && question.BountyExpiresAt > now) {
		return ExpireResult{QuestionID: question.QuestionID, Skipped: true}, nil
	}

	if e.Escrow == nil {
		return ExpireResult{}, api.ErrEscrowUnavailable
	}

	escrowID := question.BountyEscrowID
	if escrowID == "" {
		escrowID = api.BountyEscrowID(question.QuestionID)
	}

	eligible, err := e.Store.ListEligibleBountyAnswers(ctx, question.QuestionID, question.AuthorAccountID)
	if err != nil {
		return ExpireResult{}, err
	}

	candidates := make([]ranking.SplitCandidate, 0, len(eligible))
	for _, a := range eligible {
		candidates = append(candidates, ranking.SplitCandidate{
			AnswerID:        a.AnswerID,
			AuthorAccountID: a.AuthorAccountID,
			AuthorUID:       a.AuthorUID,
			NetVotes:        a.NetVotes,
			CreatedAt:       a.CreatedAt,
		})
	}
	payouts := ranking.SplitBountyProportional(question.BountyCoins, candidates, now)

	if len(payouts) > 0 {
		escrowPayouts := make([]ports.EscrowPayout, 0, len(payouts))
		for _, p := range payouts {
			escrowPayouts = append(escrowPayouts, ports.EscrowPayout{
				RecipientAccountID: p.RecipientAccountID,
				Amount:             p.Amount,
			})
		}
		if _, err := e.Escrow.Settle(ctx, ports.EscrowSettleInput{
			EscrowID:       escrowID,
			Payouts:        escrowPayouts,
			IdempotencyKey: api.BountyExpireIdempotencyKey(question.QuestionID),
			Now:            now,
		}); err != nil {
			if isAlreadySettledErr(err) {
				return ExpireResult{QuestionID: question.QuestionID, Skipped: true}, nil
			}
			return ExpireResult{}, err
		}

		_, updated, err := e.Store.FinalizeExpiredBounty(ctx, api.FinalizeExpiredBountyInput{
			QuestionID:    question.QuestionID,
			BountyStatus:  api.BountyStatusSettledAutoSplit,
			BountyPayouts: payouts,
			Now:           now,
		})
		if err != nil {
			return ExpireResult{}, err
		}
		if !updated {
			return ExpireResult{QuestionID: question.QuestionID, Skipped: true}, nil
		}

		if e.Notifications != nil {
			for _, p := range payouts {
				_ = e.Notifications.Notify(ctx, ports.NoticeEvent{
					RecipientAccountID: p.RecipientAccountID,
					Category:           "system",
					EventType:          "system_notice",
					ActorAccountID:     question.AuthorAccountID,
					ActorUID:           question.AuthorUID,
					TargetKind:         api.TargetKindAnswer,
					TargetID:           p.AnswerID,
					Title:              question.Title,
					Summary:            "Bounty split awarded: " + strconv.FormatInt(p.Amount, 10),
					LinkPath:           "/questions/" + question.QuestionID + "#answer-" + p.AnswerID,
					Priority:           "normal",
				})
			}
		}

		return ExpireResult{
			QuestionID: question.QuestionID,
			Outcome:    api.BountyStatusSettledAutoSplit,
			Payouts:    payouts,
		}, nil
	}

	// Zero eligible answers: apply configured timeoutZeroEligiblePolicy ("refund" default or "treasury").
	cfg := config.Load(ctx, e.RuntimeCfg)
	if cfg.TimeoutZeroEligiblePolicy == api.ZeroEligibleTreasury {
		treasuryPayouts := []api.BountyPayoutRecord{
			{
				RecipientAccountID: api.SystemTreasuryAccount,
				Amount:             question.BountyCoins,
				SettledAt:          now,
			},
		}
		if _, err := e.Escrow.Settle(ctx, ports.EscrowSettleInput{
			EscrowID: escrowID,
			Payouts: []ports.EscrowPayout{
				{
					RecipientAccountID: api.SystemTreasuryAccount,
					Amount:             question.BountyCoins,
				},
			},
			IdempotencyKey: api.BountyTreasuryIdempotencyKey(question.QuestionID),
			Now:            now,
		}); err != nil {
			if isAlreadySettledErr(err) {
				return ExpireResult{QuestionID: question.QuestionID, Skipped: true}, nil
			}
			return ExpireResult{}, err
		}
		_, updated, err := e.Store.FinalizeExpiredBounty(ctx, api.FinalizeExpiredBountyInput{
			QuestionID:    question.QuestionID,
			BountyStatus:  api.BountyStatusSettledAutoSplit,
			BountyPayouts: treasuryPayouts,
			Now:           now,
		})
		if err != nil {
			return ExpireResult{}, err
		}
		if !updated {
			return ExpireResult{QuestionID: question.QuestionID, Skipped: true}, nil
		}
		return ExpireResult{
			QuestionID: question.QuestionID,
			Outcome:    api.BountyStatusSettledAutoSplit,
			Payouts:    treasuryPayouts,
		}, nil
	}

	// Default policy: refund full bounty escrow back to question author.
	if _, err := e.Escrow.Refund(ctx, ports.EscrowRefundInput{
		EscrowID:       escrowID,
		IdempotencyKey: api.BountyRefundIdempotencyKey(question.QuestionID),
		Now:            now,
	}); err != nil {
		if isAlreadySettledErr(err) {
			return ExpireResult{QuestionID: question.QuestionID, Skipped: true}, nil
		}
		return ExpireResult{}, err
	}

	_, updated, err := e.Store.FinalizeExpiredBounty(ctx, api.FinalizeExpiredBountyInput{
		QuestionID:   question.QuestionID,
		BountyStatus: api.BountyStatusRefunded,
		Now:          now,
	})
	if err != nil {
		return ExpireResult{}, err
	}
	if !updated {
		return ExpireResult{QuestionID: question.QuestionID, Skipped: true}, nil
	}

	if e.Notifications != nil && question.AuthorAccountID != "" {
		_ = e.Notifications.Notify(ctx, ports.NoticeEvent{
			RecipientAccountID: question.AuthorAccountID,
			Category:           "system",
			EventType:          "system_notice",
			TargetKind:         api.TargetKindQuestion,
			TargetID:           question.QuestionID,
			Title:              question.Title,
			Summary:            "Bounty refunded: " + strconv.FormatInt(question.BountyCoins, 10),
			LinkPath:           "/questions/" + question.QuestionID,
			Priority:           "normal",
		})
	}

	return ExpireResult{
		QuestionID: question.QuestionID,
		Outcome:    api.BountyStatusRefunded,
	}, nil
}

// SweepExpiredBounties scans due held bounties in bounded batches and settles or refunds each one.
func (e Engine) SweepExpiredBounties(ctx context.Context) (SweepStats, error) {
	if e.Store == nil {
		return SweepStats{}, api.ErrStorageUnavailable
	}
	now := e.nowMillis(0)
	var stats SweepStats
	var firstErr error
	seen := map[string]struct{}{}

	for range sweepMaxBatches {
		ids, err := e.Store.ListExpiredHeldBountyIDs(ctx, now, sweepBatchSize)
		if err != nil {
			return stats, err
		}
		if len(ids) == 0 {
			break
		}
		progressed := false
		for _, id := range ids {
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			progressed = true
			stats.Scanned++
			res, err := e.ExpireQuestionBounty(ctx, id)
			if err != nil {
				stats.Failed++
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			switch {
			case res.Skipped:
				stats.Skipped++
			case res.Outcome == api.BountyStatusRefunded:
				stats.Refunded++
			default:
				stats.Settled++
			}
		}
		if len(ids) < sweepBatchSize || !progressed {
			break
		}
	}
	return stats, firstErr
}
