package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

func NewPage(conn dbconn.Connection, policy Policy, observer telemetry.Observer) Page {
	return Page{Legacy: List{DB: conn, Adapter: dbconn.Adapters{}, Policy: policy, Observer: observer}}
}
func NewDiscussion(conn dbconn.Connection, tx transaction.Transactor, profiles Sender, source clock.Source) Discussion {
	return Discussion{DB: conn, Adapter: dbconn.Adapters{}, Tx: tx, Profiles: profiles, Clock: source}
}
