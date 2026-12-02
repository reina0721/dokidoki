package awssecrets

import (
	"context"
	"errors"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/awssecrets/internal/client"
)

type Config struct{ Environment, Region, KeyID, KeySecret string }

func Load(ctx context.Context, s configport.Section) (Config, error) {
	mode, present := s.Lookup("SERVER_ENV")
	if !present {
		mode = "dev"
	}
	region, _ := s.Lookup("AWS_SECRET_REGION")
	id, _ := s.Lookup("AWS_SECRET_ACCESS_KEY")
	secret, _ := s.Lookup("AWS_SECRET_ACCESS_SECRET")
	return Config{mode, region, id, secret}, ctx.Err()
}

// Client adapts the AWS Secrets Manager GetSecretValue operation.
type Client struct {
	adapter client.Client
	gate    dependency.Gate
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

func Register(c Config, h *http.Client) (Client, error) {
	return Bind(c, h, nil)
}

func Bind(c Config, h *http.Client, channels dependency.Channels) (Client, error) {
	if c.Environment != "dev" && c.Environment != "prod" {
		return Client{}, nil
	}
	result := Client{adapter: client.New(c.Region, c.KeyID, c.KeySecret, h)}
	if channels != nil && result.Configured() {
		result.gate = channels.Channel("awssecrets")
	}
	return result, nil
}
