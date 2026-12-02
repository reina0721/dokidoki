// Package expression registers the resource directory of one assembled instance.
package expression

import (
	"context"
	"errors"

	port "github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/platform/expression/internal/catalog"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Resources = catalog.Resources

func NewResources() *Resources { return new(Resources) }

func Register(out spi.UnitSink, resources *Resources) (port.Renderer, error) {
	if out == nil || resources == nil {
		return nil, errors.New("missing expression registration inputs")
	}
	d, initialize, err := resources.Bind()
	if err != nil {
		return nil, err
	}
	err = out.Add(host.Unit{ID: "platform.expression.renderer", Init: func(ctx context.Context, _ host.ResourceScope, _ host.TaskScope) error {
		return initialize(ctx)
	}})
	if err != nil {
		return nil, err
	}
	return d, nil
}
