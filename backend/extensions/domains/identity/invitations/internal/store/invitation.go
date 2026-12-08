package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

type Invitation struct {
	InvitationID string `store:"invitationId,omitempty"`
	CreatorUUID  string `store:"creatorUUID"`
	CreatorUID   int64  `store:"creatorUid"`
	Code         string `store:"invitationCode"`
	Generated    int64  `store:"generationDateTime"`
	Disabled     bool   `store:"disabled"`
	Assignee     *int64 `store:"assignee,omitempty"`
	AssigneeUUID string `store:"assigneeUUID,omitempty"`
	Used         *int64 `store:"usedDateTime,omitempty"`
	Created      int64  `store:"createDateTime"`
	Edited       int64  `store:"editDateTime"`
}

const invitations = "user-invitation-codes"

type Issuer interface {
	LockIssuer(context.Context, int64, string) (string, int64, func() error, error)
}

type Store struct {
	Store  datastore.Store
	Issuer Issuer
}
