package store

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Invitation struct {
	Version      int    `bson:"__v" json:"-"`
	CreatorUUID  string `bson:"creatorUUID" json:"creatorUUID"`
	CreatorUID   int64  `bson:"creatorUid" json:"creatorUid"`
	Code         string `bson:"invitationCode" json:"invitationCode"`
	Generated    int64  `bson:"generationDateTime" json:"generationDateTime"`
	Pending      bool   `bson:"isPending" json:"isPending"`
	Disabled     bool   `bson:"disabled" json:"disabled"`
	Assignee     *int64 `bson:"assignee,omitempty" json:"assignee,omitempty"`
	AssigneeUUID string `bson:"assigneeUUID,omitempty" json:"assigneeUUID,omitempty"`
	Used         *int64 `bson:"usedDateTime,omitempty" json:"usedDateTime,omitempty"`
	Created      int64  `bson:"createDateTime" json:"createDateTime"`
	Edited       int64  `bson:"editDateTime" json:"editDateTime"`
}

type InvitationListItem struct {
	ID         any    `bson:"_id" json:"_id,omitempty"`
	CreatorUID int64  `bson:"creatorUid" json:"creatorUid"`
	Code       string `bson:"invitationCode" json:"invitationCode"`
	Generated  int64  `bson:"generationDateTime" json:"generationDateTime"`
	Pending    bool   `bson:"isPending" json:"isPending"`
	Assignee   *int64 `bson:"assignee,omitempty" json:"assignee,omitempty"`
	Used       *int64 `bson:"usedDateTime,omitempty" json:"usedDateTime,omitempty"`
}

const invitations = "user-invitation-codes"

type Database interface{ Database() *mongo.Database }
type Issuer interface {
	LockIssuer(context.Context, int64, string) (string, int64, func() error, error)
}
type Store struct {
	Database Database
	Tx       transaction.Transactor
	Issuer   Issuer
}
