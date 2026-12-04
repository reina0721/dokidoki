package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type Invitation struct {
	Version      int    `bson:"__v"`
	CreatorUUID  string `bson:"creatorUUID"`
	CreatorUID   int64  `bson:"creatorUid"`
	Code         string `bson:"invitationCode"`
	Generated    int64  `bson:"generationDateTime"`
	Pending      bool   `bson:"isPending"`
	Disabled     bool   `bson:"disabled"`
	Assignee     *int64 `bson:"assignee,omitempty"`
	AssigneeUUID string `bson:"assigneeUUID,omitempty"`
	Used         *int64 `bson:"usedDateTime,omitempty"`
	Created      int64  `bson:"createDateTime"`
	Edited       int64  `bson:"editDateTime"`
}

type InvitationListItem struct {
	ID         any    `bson:"_id"`
	CreatorUID int64  `bson:"creatorUid"`
	Code       string `bson:"invitationCode"`
	Generated  int64  `bson:"generationDateTime"`
	Pending    bool   `bson:"isPending"`
	Assignee   *int64 `bson:"assignee,omitempty"`
	Used       *int64 `bson:"usedDateTime,omitempty"`
}

const invitations = "user-invitation-codes"

type Database = dbconn.Connection
type Issuer interface {
	LockIssuer(context.Context, int64, string) (string, int64, func() error, error)
}
type Store struct {
	Database Database
	Tx       transaction.Transactor
	Issuer   Issuer
}
