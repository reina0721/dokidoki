package stagingsecrets

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/stagingsecrets/api"
	"github.com/reina0721/dokidoki/backend/tests/observationinputs"
)

type fixtureSecret struct{ src *observationinputs.Instance }

func (f fixtureSecret) Configured() bool { return f.src.Secrets != nil && f.src.Secrets.Configured() }
func (f fixtureSecret) GetString(ctx context.Context, key string) (string, bool, error) {
	return f.src.Secrets.GetString(ctx, key)
}
func FixtureSecret(in *observationinputs.Instance) (api.Reader, error) { return fixtureSecret{in}, nil }
