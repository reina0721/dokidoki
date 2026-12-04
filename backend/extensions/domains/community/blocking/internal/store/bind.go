package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/store/visibility"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type AccountReader = visibility.AccountReader

func NewMutations(conn dbconn.Connection, tx transaction.Transactor, accounts Targets, locks Locks, policy admission.Policy, source clock.Source) *Blocks {
	return &Blocks{DB: conn, Tx: tx, Accounts: accounts, Locks: locks, Admission: policy, Clock: source}
}
func NewList(conn dbconn.Connection, observer telemetry.Observer) *Blocks {
	return &Blocks{DB: conn, Observer: observer}
}
func NewVisibility(conn dbconn.Connection, accounts AccountReader, observer telemetry.Observer) Visibility {
	return Visibility{DB: conn, Accounts: accounts, Observer: observer}
}
