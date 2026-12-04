package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/compensation"
)

func kind(bound bool) string {
	if bound {
		return "factor"
	}
	return "general"
}

const challengeColumns = "id,code,created_ms,last_attempt_ms,sends,attempts,used"

type snapshot struct {
	api.EmailChallenge
	purpose, generation, email, actor string
	before                            sql.NullString
}

func (r *Repository) ClaimEmail(ctx context.Context, bound bool, owner, purpose string, now time.Time, max int, ttl time.Duration) (api.EmailChallenge, error) {
	var c api.EmailChallenge
	run, err := r.DB.Runner(ctx)
	if err != nil {
		return c, err
	}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).UnixMilli()
	err = run.QueryRowContext(ctx, `UPDATE verification_email_challenges SET
 attempts=(CASE WHEN coalesce(last_attempt_ms,created_ms)<? THEN 0 ELSE attempts END)+1,last_attempt_ms=?
 WHERE kind=? AND owner=? AND purpose=? AND used=0 AND created_ms>=?
 AND (CASE WHEN coalesce(last_attempt_ms,created_ms)<? THEN 0 ELSE attempts END)<? RETURNING `+challengeColumns,
		day, now.UnixMilli(), kind(bound), owner, purpose, now.Add(-ttl).UnixMilli(), day, max).Scan(&c.ID, &c.Code, &c.Created, &c.LastAttempt, &c.Sends, &c.Attempts, &c.Used)
	return c, classify(err)
}
func (r *Repository) ConsumeEmail(ctx context.Context, bound bool, c api.EmailChallenge) error {
	return r.exec(ctx, "UPDATE verification_email_challenges SET used=1,sends=0,attempts=0 WHERE kind=? AND id=? AND code=? AND created_ms=? AND used=0", kind(bound), c.ID, c.Code, c.Created)
}
func (r *Repository) ReserveEmail(ctx context.Context, in api.EmailReservationInput, now func() time.Time, counts func(api.EmailChallenge, time.Time) (int, int, bool)) (func(context.Context) error, error) {
	receipt, err := r.reserve(ctx, in, now, counts, false)
	if err != nil || receipt == nil {
		return nil, err
	}
	return func(ctx context.Context) error { _, err := receipt.Restore(ctx); return err }, nil
}
func (r *Repository) ReserveCommitted(ctx context.Context, in api.EmailReservationInput, now func() time.Time, counts func(api.EmailChallenge, time.Time) (int, int, bool)) (*api.DeliveryReservation, error) {
	return r.reserve(ctx, in, now, counts, true)
}
func (r *Repository) reserve(ctx context.Context, in api.EmailReservationInput, now func() time.Time, counts func(api.EmailChallenge, time.Time) (int, int, bool), reliable bool) (*api.DeliveryReservation, error) {
	generation := newID()
	candidateID := newID()
	for attempt := 0; ; attempt++ {
		var reservation *api.DeliveryReservation
		err := r.Boundary.OwnCommit(ctx, func(tx context.Context) error {
			var err error
			reservation, err = r.reserveInside(tx, in, now(), counts, generation, candidateID, reliable)
			return err
		})
		if err == nil {
			return reservation, nil
		}
		if errors.Is(err, transaction.ErrCommitUnknown) || attempt == 3 || (!errors.Is(err, transaction.ErrUnique) && !errors.Is(err, transaction.ErrConflict)) {
			return nil, err
		}
		if err := clock.Wait(ctx, r.Waiter, time.Millisecond); err != nil {
			return nil, err
		}
	}
}
func (r *Repository) reserveInside(ctx context.Context, in api.EmailReservationInput, at time.Time, counts func(api.EmailChallenge, time.Time) (int, int, bool), generation, candidateID string, reliable bool) (*api.DeliveryReservation, error) {
	run, err := r.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	var prev snapshot
	category := kind(in.Bound)
	err = run.QueryRowContext(ctx, "SELECT "+challengeColumns+",purpose,generation,email,actor,before_state FROM verification_email_challenges WHERE kind=? AND owner=?", category, in.Owner).Scan(&prev.ID, &prev.Code, &prev.Created, &prev.LastAttempt, &prev.Sends, &prev.Attempts, &prev.Used, &prev.purpose, &prev.generation, &prev.email, &prev.actor, &prev.before)
	existed := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	sends, attempts, allowed := counts(prev.EmailChallenge, at)
	if !allowed {
		return nil, nil
	}
	id := prev.ID
	if !existed {
		id = candidateID
	}
	millis := at.UnixMilli()
	_, err = run.ExecContext(ctx, `INSERT INTO verification_email_challenges(kind,owner,id,purpose,code,created_ms,last_attempt_ms,sends,attempts,used,generation,email,actor)
 VALUES(?,?,?,?,?,?,?,?,?,0,?,?,?) ON CONFLICT(kind,owner) DO UPDATE SET
 before_state=CASE WHEN ? THEN json_object('id',id,'purpose',purpose,'code',code,'created_ms',created_ms,'last_attempt_ms',last_attempt_ms,'sends',sends,'attempts',attempts,'used',used,'generation',generation,'email',email,'actor',actor) ELSE NULL END,
 purpose=excluded.purpose,code=excluded.code,created_ms=excluded.created_ms,last_attempt_ms=excluded.last_attempt_ms,sends=excluded.sends,attempts=excluded.attempts,used=0,generation=excluded.generation,email=excluded.email,actor=CASE WHEN excluded.actor='' THEN actor ELSE excluded.actor END`,
		category, in.Owner, id, in.Purpose, in.Code, millis, millis, sends+1, attempts, generation, in.Email, in.Actor, reliable)
	if err != nil {
		return nil, err
	}
	receipt := &api.DeliveryReservation{Restore: compensation.Once(func(ctx context.Context) (bool, error) {
		run, err := r.DB.Runner(ctx)
		if err != nil {
			return false, err
		}
		const match = " WHERE kind=? AND owner=? AND id=? AND generation=? AND created_ms=? AND code=? AND attempts=? AND used=0"
		args := []any{category, in.Owner, id, generation, millis, in.Code, attempts}
		query := "DELETE FROM verification_email_challenges" + match
		if existed {
			query = "UPDATE verification_email_challenges SET purpose=?,code=?,created_ms=?,last_attempt_ms=?,sends=?,attempts=?,used=?,generation=?,email=?,actor=?,before_state=?" + match
			args = append([]any{prev.purpose, prev.Code, prev.Created, prev.LastAttempt, prev.Sends, prev.Attempts, prev.Used, prev.generation, prev.email, prev.actor, prev.before}, args...)
		}
		res, err := run.ExecContext(ctx, query, args...)
		if err != nil {
			return false, err
		}
		n, err := res.RowsAffected()
		return n == 1, err
	})}
	if reliable {
		_, err = run.ExecContext(ctx, "INSERT INTO verification_delivery_receipts(id,kind,reserved_at,outcome,restoration,revision,open) VALUES(?,?,?,'reserved','pending',1,1)", generation, category, millis)
		if err != nil {
			return nil, err
		}
		ledger := Ledger{DB: r.DB}
		receipt.ID = generation
		receipt.Finish = func(ctx context.Context, state string) error {
			if state != "accepted" {
				return invalid
			}
			if err := ledger.record(ctx, generation, state, "none", false); err != nil {
				return err
			}
			return r.releaseBefore(ctx, category, in.Owner, generation)
		}
		receipt.Resolve = func(ctx context.Context, state string, matched bool, restoreErr error) error {
			if state != "rejected" && state != "pre_send" && state != "unknown" {
				return invalid
			}
			restoration := "superseded"
			if restoreErr != nil {
				restoration = "failed"
			} else if matched {
				restoration = "restored"
			}
			if err := ledger.record(ctx, generation, state, restoration, state == "unknown" || restoreErr != nil); err != nil {
				return err
			}
			if restoreErr != nil {
				return nil
			}
			return r.releaseBefore(ctx, category, in.Owner, generation)
		}
	}
	return receipt, nil
}

// A proven decision releases only this generation's private prior values.
func (r *Repository) releaseBefore(ctx context.Context, kind, owner, generation string) error {
	run, err := r.DB.Runner(ctx)
	if err != nil {
		return err
	}
	_, err = run.ExecContext(ctx, "UPDATE verification_email_challenges SET before_state=NULL WHERE kind=? AND owner=? AND generation=? AND before_state IS NOT NULL", kind, owner, generation)
	return err
}
