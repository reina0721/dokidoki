package videos

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexworker"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
)

type RestoreInputs struct {
	Truth    indexworker.Truth
	Boundary transaction.Boundary
	Index    publication.Index
}

func BindIndexRestorer(in RestoreInputs) (out IndexRestorer, err error) {
	return indexworker.ProjectionRestorer{Truth: in.Truth, Boundary: in.Boundary, Index: in.Index}, nil
}
