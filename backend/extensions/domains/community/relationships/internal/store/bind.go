package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/relations"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

func NewRead(conn dbconn.Connection) (api.Following, api.FeedAuthors) {
	feed := &Feed{DB: conn}
	return relations.CountMembership(feed.countMembership), feed
}
func NewChanges(conn dbconn.Connection, tx transaction.Transactor, accounts Accounts, locks SessionLock, policy admission.Policy, source clock.Source) *Feed {
	return &Feed{DB: conn, Tx: tx, Accounts: accounts, Locks: locks, Admission: policy, Clock: source}
}
func NewPages(conn dbconn.Connection, accounts Accounts, privacy Privacy) *Feed {
	return &Feed{DB: conn, Accounts: accounts, Privacy: privacy}
}
