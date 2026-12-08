package bounty

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/ports"
)

const (
	createTimeout = 2 * time.Minute
	orphanGrace   = 15 * time.Minute
	refundTimeout = 10 * time.Second
	anonAccountID = "deleted-account"
)

func ledgerMatches(q api.Question, r ports.EscrowRecord) bool {
	if r.Reason != api.CoinReasonBounty || r.RefKind != api.TargetKindQuestion || r.RefID != q.QuestionID ||
		r.EscrowID != api.BountyEscrowID(q.QuestionID) || (q.BountyEscrowID != "" && q.BountyEscrowID != r.EscrowID) ||
		r.Amount <= 0 || q.BountyCoins != r.Amount || r.PayerAccountID == "" {
		return false
	}
	if q.BountyPayerAccountID != "" {
		return r.PayerAccountID == q.BountyPayerAccountID
	}
	// Legacy anonymized questions created before bountyPayerAccountId existed have
	// AuthorAccountID == "deleted-account"; canonical EscrowID+RefID+Amount uniquely bind them.
	if q.AuthorAccountID == anonAccountID {
		return true
	}
	return r.PayerAccountID == q.AuthorAccountID
}

func (e Engine) compensate(ctx context.Context, id string, now int64) error {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), refundTimeout)
	defer cancel()
	_, err := e.Store.GetQuestion(cleanup, id)
	if !errors.Is(err, api.ErrQuestionNotFound) {
		return err
	}
	_, err = e.Escrow.Refund(cleanup, ports.EscrowRefundInput{EscrowID: api.BountyEscrowID(id), IdempotencyKey: api.BountyCompensateIdempotencyKey(id), Now: now})
	return err
}

// settle resumes the persisted decision, including when a competing request won.
func (e Engine) settle(ctx context.Context, q api.Question, d api.BountyDecision, now int64) (api.Question, bool, error) {
	if e.Escrow == nil {
		return api.Question{}, false, api.ErrEscrowUnavailable
	}
	if q.BountyDecision.Key == "" {
		var err error
		q, err = e.Store.ClaimBounty(ctx, q.QuestionID, d)
		if err != nil {
			return api.Question{}, false, err
		}
		if q.BountyStatus != api.BountyStatusHeld {
			return q, false, nil
		}
	}
	d = q.BountyDecision
	r, ok, err := e.Escrow.GetEscrow(ctx, api.BountyEscrowID(q.QuestionID))
	if err != nil {
		return api.Question{}, false, err
	}
	if !ok || !ledgerMatches(q, r) {
		return api.Question{}, false, api.ErrEscrowUnavailable
	}
	if r.Status == "held" {
		switch d.Key {
		case api.BountyRefundIdempotencyKey(q.QuestionID):
			r, err = e.Escrow.Refund(ctx, ports.EscrowRefundInput{EscrowID: r.EscrowID, IdempotencyKey: d.Key, Now: now})
		case api.BountyAcceptIdempotencyKey(q.QuestionID), api.BountyExpireIdempotencyKey(q.QuestionID), api.BountyTreasuryIdempotencyKey(q.QuestionID):
			payouts := make([]ports.EscrowPayout, 0, len(d.Payouts))
			for _, p := range d.Payouts {
				payouts = append(payouts, ports.EscrowPayout{RecipientAccountID: p.RecipientAccountID, Amount: p.Amount})
			}
			r, err = e.Escrow.Settle(ctx, ports.EscrowSettleInput{EscrowID: r.EscrowID, IdempotencyKey: d.Key, Payouts: payouts, Now: now})
		default:
			return api.Question{}, false, api.ErrBountyAlreadySettled
		}
		if err != nil {
			return api.Question{}, false, err
		}
	}
	return e.project(ctx, q, r)
}

// project always takes recipients, amounts and settlement time from the ledger.
// Frozen answer metadata is reused only for a matching recipient and amount.
func (e Engine) project(ctx context.Context, q api.Question, r ports.EscrowRecord) (api.Question, bool, error) {
	if !ledgerMatches(q, r) || r.SettledAt <= 0 {
		return api.Question{}, false, api.ErrEscrowUnavailable
	}
	id := q.QuestionID
	in := api.BountySettlement{QuestionID: id, Now: r.SettledAt}
	switch r.Status {
	case "refunded":
		if len(r.Payouts) != 0 {
			return api.Question{}, false, api.ErrEscrowUnavailable
		}
		in.Status = api.BountyStatusRefunded
	case "settled":
		// Legacy pre-upgrade escrows lack persisted Payouts; if QA already converged to a
		// terminal settled status, treat as clean no-op without opening a write transaction.
		if len(r.Payouts) == 0 && (q.BountyStatus == api.BountyStatusSettledAccepted || q.BountyStatus == api.BountyStatusSettledAutoSplit) {
			return q, false, nil
		}
		switch r.SettleIdempotencyKey {
		case api.BountyAcceptIdempotencyKey(id):
			in.Status = api.BountyStatusSettledAccepted
			if len(r.Payouts) != 1 {
				return api.Question{}, false, api.ErrEscrowUnavailable
			}
		case api.BountyExpireIdempotencyKey(id), api.BountyTreasuryIdempotencyKey(id):
			in.Status = api.BountyStatusSettledAutoSplit
		default:
			return api.Question{}, false, api.ErrEscrowUnavailable
		}
		frozen := q.BountyPayouts
		if q.BountyDecision.Key == r.SettleIdempotencyKey {
			frozen = q.BountyDecision.Payouts
		}
		metadata := make(map[string]api.BountyPayoutRecord, len(frozen))
		for _, p := range frozen {
			metadata[p.RecipientAccountID] = p
		}
		remaining := r.Amount
		seen := make(map[string]bool, len(r.Payouts))
		for _, paid := range r.Payouts {
			account := paid.RecipientAccountID
			if account == "" || seen[account] || paid.Amount <= 0 || paid.Amount > remaining {
				return api.Question{}, false, api.ErrEscrowUnavailable
			}
			seen[account] = true
			remaining -= paid.Amount
			p, match := metadata[account]
			if !match || p.Amount != paid.Amount || p.AnswerID == "" {
				p = api.BountyPayoutRecord{RecipientAccountID: account, Amount: paid.Amount}
				if account != api.SystemTreasuryAccount {
					a, err := e.Store.FindBountyAnswer(ctx, id, account, r.SettledAt)
					if err != nil && !errors.Is(err, api.ErrAnswerNotFound) {
						return api.Question{}, false, err
					}
					p.AnswerID, p.RecipientUID = a.AnswerID, a.AuthorUID
				}
			}
			p.SettledAt = r.SettledAt
			in.Payouts = append(in.Payouts, p)
		}
		if remaining != 0 {
			return api.Question{}, false, api.ErrEscrowUnavailable
		}
	default:
		return api.Question{}, false, api.ErrEscrowUnavailable
	}
	winner := q.AcceptedAnswerID
	if in.Status == api.BountyStatusSettledAccepted && len(in.Payouts) == 1 {
		winner = in.Payouts[0].AnswerID
	}
	// Avoid opening a QA write transaction on historical rows that already match the ledger.
	if q.BountyStatus == in.Status && q.BountyDecision.Key == "" && q.AcceptedAnswerID == winner && slices.Equal(q.BountyPayouts, in.Payouts) {
		return q, false, nil
	}
	return e.Store.ProjectBounty(ctx, in)
}

func (e Engine) auditRecord(ctx context.Context, r ports.EscrowRecord, now int64) (ExpireResult, error) {
	skip := ExpireResult{QuestionID: r.RefID, Skipped: true}
	if r.RefID == "" || r.EscrowID != api.BountyEscrowID(r.RefID) || r.Reason != api.CoinReasonBounty || r.RefKind != api.TargetKindQuestion {
		return skip, nil
	}
	q, err := e.Store.GetQuestion(ctx, r.RefID)
	if errors.Is(err, api.ErrQuestionNotFound) {
		if r.Status != "held" {
			return skip, nil
		}
		err = e.compensate(ctx, r.RefID, now)
		return ExpireResult{QuestionID: r.RefID, Outcome: api.BountyStatusRefunded}, err
	}
	if err != nil {
		return skip, err
	}
	if !ledgerMatches(q, r) {
		return skip, api.ErrEscrowUnavailable
	}
	if r.Status == "held" {
		if q.BountyStatus != api.BountyStatusHeld {
			return skip, api.ErrEscrowUnavailable
		}
		return e.ExpireQuestionBounty(ctx, q.QuestionID)
	}
	projected, changed, err := e.project(ctx, q, r)
	return ExpireResult{QuestionID: q.QuestionID, Skipped: !changed, Outcome: projected.BountyStatus}, err
}

type heldEscrowLister interface {
	ListHeldEscrows(ctx context.Context, reason, refKind, afterID string, createdBefore int64, limit int) ([]ports.EscrowRecord, error)
}

// auditLedger sweeps active held orphan escrows immediately (never starved behind historical
// settled rows) and advances the bounded historical cursor without opening write transactions
// on already-converged rows.
func (e Engine) auditLedger(ctx context.Context, now int64, stats *SweepStats) error {
	if e.Escrow == nil {
		return nil
	}
	var first error
	cutoff := now - orphanGrace.Milliseconds()
	if heldLister, ok := e.Escrow.(heldEscrowLister); ok {
		heldAfter := ""
		for range sweepMaxBatches {
			rows, err := heldLister.ListHeldEscrows(ctx, api.CoinReasonBounty, api.TargetKindQuestion, heldAfter, cutoff, sweepBatchSize)
			if err != nil {
				first = errors.Join(first, err)
				break
			}
			for _, r := range rows {
				if err := ctx.Err(); err != nil {
					return errors.Join(first, err)
				}
				res, err := e.auditRecord(ctx, r, now)
				switch {
				case err != nil:
					stats.Failed++
					if first == nil {
						first = err
					}
				case !res.Skipped && res.Outcome == api.BountyStatusRefunded:
					stats.Refunded++
				case !res.Skipped:
					stats.Settled++
				}
				heldAfter = r.EscrowID
			}
			if len(rows) < sweepBatchSize {
				break
			}
		}
	}
	after, err := e.Store.BountyAuditCursor(ctx)
	if err != nil {
		return errors.Join(first, err)
	}
	for range sweepMaxBatches {
		previous := after
		rows, err := e.Escrow.ListEscrows(ctx, api.CoinReasonBounty, api.TargetKindQuestion, after, cutoff, sweepBatchSize)
		if err != nil {
			return errors.Join(first, err)
		}
		for _, r := range rows {
			if err := ctx.Err(); err != nil {
				return errors.Join(first, err)
			}
			res, err := e.auditRecord(ctx, r, now)
			switch {
			case err != nil:
				stats.Failed++
				if first == nil {
					first = err
				}
			case !res.Skipped && res.Outcome == api.BountyStatusRefunded:
				stats.Refunded++
			case !res.Skipped:
				stats.Settled++
			}
			after = r.EscrowID
		}
		if len(rows) < sweepBatchSize {
			after = ""
		}
		if previous != after {
			if err := e.Store.SetBountyAuditCursor(ctx, after); err != nil {
				return errors.Join(first, err)
			}
		}
		if after == "" {
			break
		}
	}
	return first
}
