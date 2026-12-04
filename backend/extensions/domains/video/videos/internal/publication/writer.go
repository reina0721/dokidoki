package publication

import (
	"context"
	"errors"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
)

// ErrReviewReceiptFound records positive evidence for an otherwise unacknowledged commit.
var ErrReviewReceiptFound = errors.New("matching review commit receipt found")

type Subject = struct {
	UUID string
	UID  *int64
}
type Accounts interface {
	ProfileAccount(context.Context, Subject, string) (string, int64, error)
}
type Locks interface {
	LockSession(context.Context, string, string) (int64, func() error, error)
}
type References interface {
	Attach(context.Context, string, string, string, string, string) error
	Mark(context.Context, string, string) error
}
type Profiles interface {
	HasUploader(context.Context, string) (bool, error)
}
type Writer struct {
	Records    api.Records
	Boundary   transaction.Boundary
	Accounts   Accounts
	Locks      Locks
	Profiles   Profiles
	References References
	Intents    Intents
	IDs        entropy.EmbeddedIDs
	Clock      clock.Source
}

func (w Writer) NewPartID() string { return w.IDs.NextEmbeddedID() }
func (w Writer) ReadAuthoritative(ctx context.Context, id int64) (api.IndexSource, bool, error) {
	return w.Records.ReadAuthoritative(ctx, id)
}
func (w Writer) Recheck(ctx context.Context, id int64) error { return w.Intents.Recheck(ctx, id) }

// Keep the session checked by the HTTP guard valid through this particular commit.
func (w Writer) withActor(ctx context.Context, uid int64, token string, do func(string) error) error {
	if token == "" {
		return ErrActor
	}
	uuid, observed, err := w.Accounts.ProfileAccount(ctx, Subject{UID: &uid}, token)
	if missing, ok := fault.As[interface {
		error
		AccountAbsent() bool
	}](err); ok && missing.AccountAbsent() {
		return ErrActor
	}
	if err != nil {
		return err
	}
	if uuid == "" || observed != uid {
		return ErrActor
	}
	current, restore, err := w.Locks.LockSession(ctx, uuid, token)
	if _, ok := fault.As[interface {
		error
		AccountLockReason() string
	}](err); ok {
		return ErrActor
	}
	if err != nil {
		return err
	}
	if current != uid {
		return ErrActor
	}
	if err = do(uuid); err != nil {
		return err
	}
	return restore()
}
func (w Writer) SaveVideoUpload(ctx context.Context, uid int64, token string, in api.Submission) (int64, error) {
	var number int64
	err := w.Boundary.OwnCommit(ctx, func(tx context.Context) error {
		return w.withActor(tx, uid, token, func(actor string) error {
			id, err := w.Records.AllocateVideoNumber(tx)
			if err != nil {
				return err
			}
			if !api.AllocatableVideoNumber(id) {
				return ErrVideoID
			}
			if err = w.Records.InsertSubmission(tx, id, uid, actor, in); err != nil {
				return err
			}
			owner, entity := strconv.FormatInt(uid, 10), "video/"+strconv.FormatInt(id, 10)
			if err = w.References.Attach(tx, owner, "video-cover", entity, "cover", in.Image); err != nil {
				return err
			}
			for n, part := range in.Parts {
				if err = w.References.Attach(tx, owner, "video-stream", entity, "part/"+strconv.Itoa(n), part.Link); err != nil {
					return err
				}
			}
			number = id
			return nil
		})
	})
	if err != nil {
		return 0, err
	}
	return number, nil
}
func (w Writer) PrepareModeration(ctx context.Context, id, uid int64, token string, change api.Change) (api.ReviewPlan, error) {
	var plan api.ReviewPlan
	op := w.IDs.NextEmbeddedID()
	err := w.Boundary.OwnCommit(ctx, func(tx context.Context) error {
		return w.withActor(tx, uid, token, func(actor string) error {
			proof, err := w.Records.ReadForModeration(tx, id, change)
			if err != nil {
				return err
			}
			if change == api.Approve && proof.Source.EncodingError != nil {
				return proof.Source.EncodingError
			}
			if change == api.Remove {
				if proof.Uploader == "" {
					return api.ErrNotFound
				}
				ok, err := w.Profiles.HasUploader(tx, proof.Uploader)
				if err != nil {
					return err
				}
				if !ok {
					return api.ErrNotFound
				}
			}
			intent := api.ReviewIntent{Identity: proof.Identity, Revision: proof.Revision, Actor: actor, UID: uid, Change: change, OperationID: op, Publish: change == api.Approve, Source: proof.Source}
			gen, err := w.Intents.BeginReview(tx, id, intent)
			plan = api.ReviewPlan{Proof: proof, Generation: gen, Actor: actor, OperationID: op}
			return err
		})
	})
	return plan, err
}
func (w Writer) CommitModeration(ctx context.Context, id, uid int64, token string, change api.Change, plan api.ReviewPlan) (bool, error) {
	var changed bool
	err := w.Boundary.OwnCommit(ctx, func(tx context.Context) error {
		return w.withActor(tx, uid, token, func(actor string) error {
			if actor != plan.Actor {
				return ErrActor
			}
			if err := w.Intents.GuardReview(tx, id, plan.Generation); err != nil {
				return err
			}
			stage := "approved"
			if change == api.Remove {
				ok, err := w.Profiles.HasUploader(tx, plan.Proof.Uploader)
				if err != nil {
					return err
				}
				if !ok {
					return api.ErrNotFound
				}
				stage = "archived"
			}
			var err error
			changed, err = w.Records.FinalizeReview(tx, id, plan.Proof, change, uid, actor, clock.Now(w.Clock))
			if err != nil {
				return err
			}
			if err = w.References.Mark(tx, "video/"+strconv.FormatInt(id, 10), stage); err != nil {
				return err
			}
			return w.Intents.ConfirmReview(tx, id, plan.Generation)
		})
	})
	if errors.Is(err, transaction.ErrCommitUnknown) {
		probe, stop := context.WithTimeout(context.WithoutCancel(ctx), recoveryTimeout)
		defer stop()
		committed, readErr := w.Intents.ReviewCommitted(probe, id, plan.Generation, plan.OperationID)
		if readErr != nil {
			return false, errors.Join(err, readErr)
		}
		if committed {
			return false, errors.Join(err, ErrReviewReceiptFound)
		}
	}
	return err == nil && changed, err
}
