package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

func NewAuthors(conn dbconn.Connection) Authors {
	return Authors{Groups: &FeedGroups{Database: conn}}
}
func NewRepository(conn dbconn.Connection, tx transaction.Transactor, accounts Accounts, references AssetReferences, source clock.Source) *FeedGroups {
	return &FeedGroups{Database: conn, Tx: tx, Accounts: accounts, References: references, Clock: source}
}
func NewAssetReader(conn dbconn.Connection) AssetReader {
	return AssetReader{Database: conn}
}
