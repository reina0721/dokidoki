package textvault

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
)

type reader struct{}

func Bind() (value secrets.Reader, err error) { return reader{}, nil }

func (reader) Configured() bool { return true }

func (reader) ReadResource(ctx context.Context, id secrets.Resource) (secrets.Text, error) {
	if err := ctx.Err(); err != nil {
		return secrets.Text{}, err
	}
	if id != secrets.Resource("console.staging-backend") {
		return secrets.Text{}, errors.New("unexpected logical resource")
	}
	return secrets.Text{State: secrets.Present, Value: `{"msg":"served by external vault"}`}, nil
}
