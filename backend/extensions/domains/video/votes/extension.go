package votes

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/ballot"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/persistence"
)

type Database = persistence.Database
type Accounts = persistence.Accounts

func RegisterSummary(db Database, accounts Accounts) (api.Reader, error) {
	return ballot.Summary{Accounts: persistence.Viewer{Accounts: accounts}, Counts: persistence.Votes{DB: db}}, nil
}
