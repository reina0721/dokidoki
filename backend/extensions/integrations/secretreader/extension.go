package secretreader

import (
	"context"
	"errors"
	"maps"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/secretreader/internal/client"
)

type Config struct {
	Region, KeyID, KeySecret string
	Resources                map[string]string
	Budget                   dependency.Policy
}

func Load(ctx context.Context, s configport.Section) (Config, error) {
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
	return Config{Region: region, KeyID: id, KeySecret: secret, Resources: map[string]string{"console.staging-backend": physical}, Budget: budget}, ctx.Err()
}

type Reader = secrets.Reader

type reader struct {
	resources map[string]string
	adapter   client.Client
	gate      dependency.Gate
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
	physical := c.resources[string(resource)]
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
	Settings Config
	Client   *http.Client
	Gates    dependency.Factory
}

func Bind(in Inputs) (secrets Reader, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "secret.read"}, in.Settings.Budget)
	if err != nil {
		return nil, err
	}
	return reader{resources: maps.Clone(in.Settings.Resources), adapter: client.New(in.Settings.Region, in.Settings.KeyID, in.Settings.KeySecret, in.Client), gate: gate}, nil
}
