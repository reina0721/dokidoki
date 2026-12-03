package history

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
)

type Outcome uint8

const (
	EntryInvalid Outcome = iota
	OwnerMismatch
	MissingSession
	AccountUnreadable
	MissingUID
	OriginRejected
	MergeFailed
	Merged
	TitleInvalid
	SessionRejected
	ReadFailed
	Listed
)

type MergeResult struct {
	Outcome Outcome
	Entry   map[string]any
}
type Listing struct {
	Outcome Outcome
	Entries []map[string]any
}

type Subject = struct {
	UUID string
	UID  *int64
}
type Accounts interface {
	ProfileAccount(context.Context, Subject, string) (string, int64, error)
	ValidSession(context.Context, Subject, string) (bool, error)
}
type Validator interface{ ValidDTO(any, ...string) bool }
type Merges interface {
	MergeBrowsingHistory(context.Context, string, int64, string, string, *string, int64) (map[string]any, error)
}
type Filtering interface {
	FilterBrowsingHistory(context.Context, int64, string) ([]map[string]any, error)
}
type Service struct {
	Clock      clock.Source
	Policy     admission.Policy
	Accounts   Accounts
	Validation Validator
	Merges     Merges
	Filter     Filtering
}
type HistoryEntry struct {
	UUID     string `validate:"required"`
	Category string `validate:"oneof=video photo comment"`
	ID       string `validate:"required"`
	Anchor   *string
}

func (s Service) Merge(ctx context.Context, cookieUUID, token string, in HistoryEntry) MergeResult {
	if !s.Validation.ValidDTO(in) {
		return MergeResult{Outcome: EntryInvalid}
	}
	if in.UUID != cookieUUID {
		return MergeResult{Outcome: OwnerMismatch}
	}
	if token == "" {
		return MergeResult{Outcome: MissingSession}
	}
	_, uid, err := s.Accounts.ProfileAccount(ctx, Subject{UUID: cookieUUID}, token)
	if err != nil {
		return MergeResult{Outcome: AccountUnreadable}
	}
	if uid <= 0 {
		return MergeResult{Outcome: MissingUID}
	}
	if !admission.AllowOrigin(ctx, s.Policy, admission.Guarded) {
		return MergeResult{Outcome: OriginRejected}
	}
	row, err := s.Merges.MergeBrowsingHistory(ctx, cookieUUID, uid, in.Category, in.ID, in.Anchor, clock.Now(s.Clock).UnixMilli())
	if err != nil {
		return MergeResult{Outcome: MergeFailed}
	}
	return MergeResult{Outcome: Merged, Entry: row}
}
