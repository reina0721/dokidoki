package api

import (
	"context"
	"errors"
)

type notFoundError struct{}

func (notFoundError) Error() string  { return "feed group not found" }
func (notFoundError) NotFound() bool { return true }

var (
	ErrNotFound error = notFoundError{}
	ErrMembers        = errors.New("feed group member resolution failed")
	ErrCapacity       = errors.New("feed group member capacity exceeded")
	ErrBlocked        = errors.New("feed group member is blocked")
)

type Group struct {
	GroupID       string
	OwnerID       string
	Name          string
	Cover         string
	MemberIDs     []string
	PendingReview bool
	CreatedAt     int64
	UpdatedAt     int64
}

type CreateInput struct {
	OwnerAccountID string
	Name           string
	Cover          string
	MemberUIDs     []int64
	Now            int64
}

type UpdateInput struct {
	GroupID        string
	OwnerAccountID string
	Name           *string
	Cover          *string
	Now            int64
}

type ListQuery struct {
	OwnerAccountID string
	Page           int
	PageSize       int
}

type AdminRejectInput struct {
	GroupID    string
	ClearCover bool
	ResetName  bool
	Now        int64
}

type Repository interface {
	Create(ctx context.Context, in CreateInput) (Group, error)
	List(ctx context.Context, q ListQuery) ([]Group, int64, error)
	Update(ctx context.Context, in UpdateInput) (Group, error)
	DeleteOwned(ctx context.Context, ownerAccountID, groupID string) error
	AddMembers(ctx context.Context, ownerAccountID, groupID string, uids []int64, now int64) (Group, error)
	RemoveMember(ctx context.Context, ownerAccountID, groupID string, uid int64, now int64) error
	AdminApprove(ctx context.Context, groupID string, now int64) error
	AdminReject(ctx context.Context, in AdminRejectInput) (Group, error)
	AdminDelete(ctx context.Context, groupID string) error
	ListPending(ctx context.Context, page, pageSize int) ([]Group, int64, error)
}
