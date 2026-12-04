package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

func NewReader(conn dbconn.Connection, rules ContentRules) Reader {
	return Reader{DB: conn, Docs: dbconn.Adapters{}, Profiles: ProfileJoins{}, Blocking: HomePolicy{Rules: rules}}
}
func NewWriter(conn dbconn.Connection, tx transaction.Transactor, refs AssetReferences, accounts Accounts, profiles UploaderProfiles, source clock.Source) Writer {
	return Writer{DB: conn, Docs: dbconn.Adapters{}, Tx: tx, IDs: VideoIDs{DB: conn}, References: refs, Accounts: accounts, Profiles: profiles, Clock: source}
}
