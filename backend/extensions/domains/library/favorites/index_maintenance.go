//go:build !dokidoki_independent_store

package favorites

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	native "github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/mongo/maintenance"
)

type InspectionInputs struct {
	Reader native.Inspector
	Out    port.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(native.Inspection(in.Reader))
}
