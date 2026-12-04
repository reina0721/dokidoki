package videos

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
)

type PublicationInputs struct {
	Records    api.Records
	Boundary   transaction.Boundary
	Accounts   publication.Accounts
	Locks      publication.Locks
	Profiles   publication.Profiles
	References publication.References
	Intents    PublicationIntents
	IDs        entropy.EmbeddedIDs
	Clock      clock.Source
}

func BindPublication(in PublicationInputs) (result api.Publication, err error) {
	return publication.Writer{Records: in.Records, Boundary: in.Boundary, Accounts: in.Accounts, Locks: in.Locks, Profiles: in.Profiles, References: in.References, Intents: in.Intents, IDs: in.IDs, Clock: in.Clock}, nil
}
