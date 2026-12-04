package secretreader

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/secretreader/internal/client"
)

type Config = client.Config

func Load(ctx context.Context, s configport.Section) (Config, error) { return client.Load(ctx, s) }

// reader adapts the AWS Secrets Manager GetSecretValue operation.
type reader struct {
	bindings secrets.Bindings
	adapter  interface {
		Configured() bool
		GetString(context.Context, string) (string, bool, error)
	}
	gate dependency.Gate
}

func (c reader) Configured() bool { return c.adapter.Configured() }
func (c reader) getString(ctx context.Context, name string) (value string, present bool, err error) {
	if !c.Configured() {
		return "", false, errors.New("secret reader is not configured")
	}
	work, finish, err := dependency.Begin(ctx, c.gate)
	if err != nil {
		return "", false, err
	}
	defer func() { finish(err != nil && ctx.Err() == nil) }()
	return c.adapter.GetString(work, name)
}

// ReadResource resolves a declared logical resource inside this adapter.
func (c reader) ReadResource(ctx context.Context, resource secrets.Resource) (secrets.Text, error) {
	if err := ctx.Err(); err != nil {
		return secrets.Text{}, err
	}
	physical := c.bindings[resource]
	if physical == "" {
		return secrets.Text{State: secrets.Unbound}, nil
	}
	value, present, err := c.getString(ctx, physical)
	if err != nil {
		return secrets.Text{}, err
	}
	if !present {
		return secrets.Text{State: secrets.Absent}, nil
	}
	return secrets.Text{State: secrets.Present, Value: value}, nil
}

type Inputs struct {
	Sources  telemetry.Sources
	Settings Config
	Client   *http.Client
	Gates    dependency.Factory
}

func Bind(in Inputs) (result secrets.Reader, err error) {
	telemetry.SelectSource(in.Sources, "integrations.secret-reader.read")
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "secret.read"}, in.Settings.Budget)
	if err != nil {
		return nil, err
	}
	return reader{bindings: in.Settings.Bindings.Clone(), adapter: client.New(in.Settings.Region, in.Settings.KeyID, in.Settings.KeySecret, in.Client), gate: gate}, nil
}
