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

type Inputs struct {
	Settings Settings
	Observer telemetry.Observer
}

func Register(in Inputs) (available port.Channels, err error) {
	result := make(channels, len(in.Settings.policies))
	for i, input := range inputs() {
		result[input.name] = channel.New(input.name, in.Settings.policies[i], in.Observer)
	}
	return result, nil
}
