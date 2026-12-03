package review

import (
	"context"
	"math"
	"slices"

	"github.com/matoous/go-nanoid/v2"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
)

const accountAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

type Mutations interface {
	Approve(context.Context, string) error
	SaveProfile(context.Context, string, int64, profile.Fields) (profile.Fields, error)
}
type Store interface {
	Mutations
	Reviews(context.Context, Query) ([]profile.Fields, int64, error)
}

type Service struct {
	Clock     clock.Source
	Random    entropy.Generator
	Store     Store
	Accounts  identity.Accounts
	Bootstrap identity.Bootstrap
	Names     interface {
		Username(context.Context, string, string) profile.Outcome
	}
}

func (s Service) Reviews(ctx context.Context, q Query, order string) profile.Outcome {
	out := profile.Outcome{Disposition: audit.Denied, BlockedOnly: q.BlockedOnly}
	if !slices.Contains([]string{"uid", "createDateTime", "editDateTime", "username", "userNickname"}, q.Sort) || (order != "ascend" && order != "descend") {
		out.Code = profile.InvalidSort
		return out
	}
	if q.Page < 1 || q.Size < 1 || q.Page-1 > math.MaxInt64/q.Size {
		out.Code = profile.InvalidPage
		return out
	}
	rows, total, err := s.Store.Reviews(ctx, q)
	if err != nil {
		out.Disposition = audit.Failed
		out.Cause, out.Code = err, profile.ReviewReadFailed
		return out
	}
	out.Disposition = audit.Allowed
	out.Count = total
	out.Code = profile.ReviewsRead
	out.Rows = rows
	return out
}

func (s Service) Approve(ctx context.Context, uuid string) profile.Outcome {
	if err := s.Store.Approve(ctx, uuid); err != nil {
		outcome := audit.WriteFailure(err)
		if fault.Is(err, profile.ErrMissing) {
			outcome = audit.Denied
		}
		return profile.Outcome{Disposition: outcome, Cause: err, Code: profile.ApprovalFailed}
	}
	return profile.Outcome{Disposition: audit.Succeeded, Code: profile.Approved}
}

func (s Service) Clear(ctx context.Context, actor string, uid int64) profile.Outcome {
	uuid, _, err := s.Accounts.ProfileAccount(ctx, identity.Subject{UID: &uid}, "")
	if err != nil || uuid == "" {
		return profile.Outcome{Disposition: lookupOutcome(err), Cause: err, Code: profile.ClearSubjectMissing}
	}
	patch := profile.Fields{"userNickname": "[cleaned]", "avatar": "", "userBannerImage": "", "signature": "", "gender": "", "label": []any{}, "userBirthday": "", "userProfileMarkdown": "", "userLinkedAccounts": []any{}, "userWebsite": map[string]any{"websiteName": "", "websiteUrl": ""}, "isUpdatedAfterReview": false, "editOperatorUUID": actor, "editDateTime": clock.Now(s.Clock).UnixMilli()}
	for attempt := 0; attempt < 5; attempt++ {
		suffix, generateErr := s.generate(6)
		if generateErr != nil {
			return profile.Outcome{Disposition: audit.Failed, Cause: generateErr, Code: profile.ClearNameGenerationFailed}
		}
		patch["username"] = uuid + "_" + suffix
		_, err = s.Store.SaveProfile(ctx, uuid, uid, patch)
		if reason, ok := fault.As[interface {
			error
			ProfileNameConflict() bool
		}](err); !ok || !reason.ProfileNameConflict() {
			break
		}
	}
	if err != nil {
		return profile.Outcome{Disposition: audit.WriteFailure(err), Cause: err, Code: profile.ClearWriteFailed}
	}
	return profile.Outcome{Disposition: audit.Succeeded, Code: profile.Cleared}
}

func (s Service) PrepareEdit(ctx context.Context, uid int64, patch profile.Fields) (string, profile.Outcome) {
	name, ok := patch["username"].(string)
	if !ok {
		return "", profile.Outcome{Disposition: audit.Denied, Code: profile.InvalidEditName}
	}
	if name != "" {
		available := s.Names.Username(ctx, profile.NormalizeUsername(name), "")
		if available.Code != profile.NameAvailable && available.Code != profile.NameTaken {
			return "", profile.Outcome{Disposition: audit.Failed, Cause: available.Cause, Code: profile.EditNameCheckFailed}
		}
		if available.Code != profile.NameAvailable {
			return "", profile.Outcome{Disposition: audit.Denied, Code: profile.EditNameUnavailable}
		}
	}
	uuid, _, err := s.Accounts.ProfileAccount(ctx, identity.Subject{UID: &uid}, "")
	if err != nil || uuid == "" {
		return "", profile.Outcome{Disposition: lookupOutcome(err), Cause: err, Code: profile.EditSubjectMissing}
	}
	return uuid, profile.Outcome{Code: profile.EditPrepared}
}

func (s Service) Edit(ctx context.Context, actor, uuid string, uid int64, patch profile.Fields) profile.Outcome {
	patch["editOperatorUUID"] = actor
	patch["editDateTime"] = clock.Now(s.Clock).UnixMilli()
	_, err := s.Store.SaveProfile(ctx, uuid, uid, patch)
	if err != nil {
		return profile.Outcome{Disposition: audit.WriteFailure(err), Cause: err, Code: profile.EditFailed}
	}
	return profile.Outcome{Disposition: audit.Succeeded, Code: profile.Edited}
}

func RotationFailure(err error) profile.Outcome {
	return profile.Outcome{Disposition: audit.WriteFailure(err), Cause: err, Code: profile.RotationFailed}
}

func (s Service) Rotate(ctx context.Context) profile.Outcome {
	count, err := s.rotateHints(ctx)
	if err != nil {
		return RotationFailure(err)
	}
	outcome := audit.Succeeded
	if count == 0 {
		outcome = audit.Unchanged
	}
	return profile.Outcome{Disposition: outcome, Code: profile.Rotated, Count: count}
}

func lookupOutcome(err error) audit.Outcome {
	reason, absent := fault.As[interface {
		error
		AccountAbsent() bool
	}](err)
	if err == nil || (absent && reason.AccountAbsent()) {
		return audit.Denied
	}
	return audit.Failed
}

func (s Service) generate(n int) (string, error) {
	if s.Random == nil {
		return gonanoid.Generate(accountAlphabet, n)
	}
	return s.Random.Generate(accountAlphabet, n)
}

func (s Service) rotateHints(ctx context.Context) (count int64, err error) {
	newHint := func() (string, error) { return s.generate(64) }
	if store, ok := s.Bootstrap.(interface {
		RotateHintsWith(context.Context, func() (string, error), clock.Source) (int64, error)
	}); ok {
		return store.RotateHintsWith(ctx, newHint, s.Clock)
	}

	// The original synchronous callback cannot return an error. Unwind only
	// our generation failure, never a panic from the provider itself.
	var generationErr error
	stop := new(int)
	defer func() {
		if v := recover(); v != nil && v != stop {
			panic(v)
		}
		if generationErr != nil {
			count, err = 0, generationErr
		}
	}()
	return s.Bootstrap.RotateHints(ctx, func() string {
		if generationErr != nil {
			panic(stop)
		}
		hint, e := newHint()
		if e != nil {
			generationErr = e
			panic(stop)
		}
		return hint
	})
}
