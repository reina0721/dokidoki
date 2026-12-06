package comments

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/targets"
)

type Targets = targets.Targets

func NewTargets() *Targets {
	return targets.NewTargets()
}

type TargetInputs struct {
	Targets *Targets
}

func BindTargets(in TargetInputs) (result api.TargetRegistry, err error) {
	return in.Targets.Seal(), nil
}
