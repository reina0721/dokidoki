package votes

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/ballot"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/persistence"
)

type Database = persistence.Database
type Accounts = persistence.Accounts

type SummaryInputs struct {
	Database Database
	Accounts Accounts
}

func BindSummary(in SummaryInputs) (result api.Reader, bindErr error) {
	return ballot.Summary{Accounts: persistence.Viewer{Accounts: in.Accounts}, Counts: persistence.Votes{DB: in.Database}}, nil
}

func RegisterSummary(db Database, accounts Accounts) (api.Reader, error) {
	return BindSummary(SummaryInputs{Database: db, Accounts: accounts})
}
