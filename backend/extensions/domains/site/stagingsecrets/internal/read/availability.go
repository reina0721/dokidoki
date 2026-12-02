package read

import (
	"reflect"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/stagingsecrets/api"
)

type Secrets struct {
	enabled bool
	name    string
	client  api.Reader
}

func New(env, name string, c api.Reader) *Secrets {
	if value := reflect.ValueOf(c); value.Kind() == reflect.Pointer && value.IsNil() {
		c = nil
	}
	return &Secrets{enabled: env == "dev" || env == "prod", name: name, client: c}
}

// Availability checks whether this deployment can serve staging secrets.
func (s *Secrets) Availability() error {
	switch {
	case s == nil || !s.enabled:
		return Environment
	case s.client == nil || !s.client.Configured():
		return unavailable
	}
	return nil
}
