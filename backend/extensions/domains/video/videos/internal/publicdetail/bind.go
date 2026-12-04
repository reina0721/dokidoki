package publicdetail

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

func Bind(id string, strict api.Views, source Source, cfg Settings, observer telemetry.Observer, units spi.UnitSink) (api.Views, error) {
	if !cfg.Enabled() {
		if units != nil {
			return strict, units.Add(host.Unit{ID: id})
		}
		return strict, nil
	}
	if units == nil {
		return nil, errors.New("shared video detail requires a task owner")
	}
	shared := New(strict, source, cfg, observer)
	unit := shared.Unit()
	unit.ID = id
	return shared, units.Add(unit)
}
