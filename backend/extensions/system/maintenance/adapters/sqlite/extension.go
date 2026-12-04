package sqlite

import (
	"errors"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	store "github.com/reina0721/dokidoki/backend/extensions/system/maintenance/internal/store/sqlite"
)

type Setup = struct {
	ID         string
	Version    int
	Statements []string
}
type SetupSink interface{ AddSetup(Setup) error }

func RegisterSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "maintenance-checkpoints", Version: 1, Statements: []string{store.Schema}})
}

type CheckpointInputs struct {
	Database store.Database
	Boundary store.Joined
}

func BindCheckpoints(in CheckpointInputs) (result port.Checkpoints, err error) {
	if in.Database == nil || in.Boundary == nil {
		return nil, errors.New("missing maintenance checkpoint dependency")
	}
	return store.Store{Database: in.Database, Boundary: in.Boundary}, nil
}
