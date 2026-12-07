// Package storage owns the engine-neutral Tier 0 storage topology router,
// local-key configuration lock policy, and aggregated storage write-readiness probe.
package storage

import (
	"context"
	"errors"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/storage/internal/readiness"
	"github.com/reina0721/dokidoki/backend/extensions/system/storage/internal/topology"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Settings = topology.Settings
type Probes = readiness.Collection

func NewProbes() *Probes { return readiness.NewCollection() }

func LoadTopology(ctx context.Context, section configport.Section) (Settings, error) {
	return topology.Parse(ctx, section)
}

type RouterInputs struct {
	Units    spi.UnitSink
	Settings Settings
}

type RouterOutputs struct {
	Router      storageport.Router
	LocalPolicy configport.LocalKeyPolicy
}

func RegisterRouter(in RouterInputs) (result RouterOutputs, err error) {
	router := topology.NewRouter(in.Settings.Topology)
	if in.Units != nil {
		if err := in.Units.Add(host.Unit{
			ID: "system.storage.router",
			Init: func(context.Context, host.ResourceScope, host.TaskScope) error {
				return in.Settings.Topology.Validate()
			},
		}); err != nil {
			return RouterOutputs{}, err
		}
	}
	return RouterOutputs{
		Router:      router,
		LocalPolicy: in.Settings.LocalPolicy,
	}, nil
}

type ReadinessInputs struct {
	Probes *Probes
}

func RegisterReadiness(in ReadinessInputs) (check func(context.Context) error, err error) {
	if in.Probes == nil {
		return nil, errors.New("missing storage readiness probe collector")
	}
	return in.Probes.CheckAll, nil
}
