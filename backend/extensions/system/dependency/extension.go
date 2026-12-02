package dependency

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/system/dependency/internal/channel"
)

func inputs() [5]struct{ name, key string } {
	return [...]struct{ name, key string }{
		{"cfimages", "DEPENDENCY_CFIMAGES_POLICY"},
		{"cfstream", "DEPENDENCY_CFSTREAM_POLICY"},
		{"elasticvideo", "DEPENDENCY_ELASTICVIDEO_POLICY"},
		{"awssecrets", "DEPENDENCY_AWSSECRETS_POLICY"},
		{"smtp", "DEPENDENCY_SMTP_POLICY"},
	}
}

type Settings struct{ policies [5]channel.Policy }
type channels map[string]port.Gate

func (c channels) Channel(name string) port.Gate { return c[name] }

func Register(cfg Settings, observer telemetry.Observer) (port.Channels, error) {
	result := make(channels, len(cfg.policies))
	for i, input := range inputs() {
		result[input.name] = channel.New(input.name, cfg.policies[i], observer)
	}
	return result, nil
}
