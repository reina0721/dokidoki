package sequence

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

var (
	ErrRace       = errors.New("maintenance sequence changed concurrently")
	errDefinition = maintenance.ErrRepairDefinition
	errRun        = errors.New("maintenance database operation failed")
)
