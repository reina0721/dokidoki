package awssecrets

import (
	"context"
	"errors"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/awssecrets/internal/client"
)

type Config struct {
	Environment, Region, KeyID, KeySecret, StagingSecretID string
	Budget                                                 dependency.Policy
}

func Load(ctx context.Context, s configport.Section) (Config, error) {
	mode, present := s.Lookup("SERVER_ENV")
	if !present {
		mode = "dev"
	}
	region, _ := s.Lookup("AWS_SECRET_REGION")
	id, _ := s.Lookup("AWS_SECRET_ACCESS_KEY")
	secret, _ := s.Lookup("AWS_SECRET_ACCESS_SECRET")
	physical, present := s.Lookup("AWS_STAGING_BACKEND_SECRET_ID")
	old, legacy := s.Lookup("AWS_SECRET_NAME")
	if present && legacy && physical != old {
		return Config{}, &configport.FieldError{Field: "AWS_STAGING_BACKEND_SECRET_ID"}
	}
	if !present {
		physical = old
	}
	budget, err := dependency.LoadPolicy(s, "SECRET_READ_DEPENDENCY_POLICY", "DEPENDENCY_AWSSECRETS_POLICY")
	if err != nil {
		return Config{}, err
	}
	return Config{Environment: mode, Region: region, KeyID: id, KeySecret: secret, StagingSecretID: physical, Budget: budget}, ctx.Err()
}

// Client adapts the AWS Secrets Manager GetSecretValue operation.
type Client struct {
	physical string
	adapter  client.Client
	gate     dependency.Gate
}

func (c Client) Configured() bool { return c.adapter.Configured() }
func (c Client) GetString(ctx context.Context, name string) (value string, present bool, err error) {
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
func (c Client) ReadResource(ctx context.Context, resource secrets.Resource) (secrets.Text, error) {
	if resource != "console.staging-backend" || c.physical == "" {
		return secrets.Text{State: secrets.Unbound}, nil
	}
	value, present, err := c.GetString(ctx, c.physical)
	if err != nil {
		return secrets.Text{}, err
	}
	if !present {
		return secrets.Text{State: secrets.Absent}, nil
	}
	return secrets.Text{State: secrets.Present, Value: value}, nil
}

func Register(c Config, h *http.Client) (Client, error) {
	return Bind(Inputs{Settings: c, Client: h})
}

type Inputs struct {
	Settings Config
	Client   *http.Client
	Gates    dependency.Factory
}

func Bind(in Inputs) (secrets Client, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "secret.read", LegacyMetric: "awssecrets"}, in.Settings.Budget)
	if err != nil {
		return Client{}, err
	}
	if in.Settings.Environment != "dev" && in.Settings.Environment != "prod" {
		return Client{}, nil
	}
	return Client{physical: in.Settings.StagingSecretID, adapter: client.New(in.Settings.Region, in.Settings.KeyID, in.Settings.KeySecret, in.Client), gate: gate}, nil
}
