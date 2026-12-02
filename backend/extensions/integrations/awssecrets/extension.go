package awssecrets

import (
	"context"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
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
type Client struct{ adapter client.Client }

func (c Client) Configured() bool { return c.adapter.Configured() }
func (c Client) GetString(ctx context.Context, name string) (string, bool, error) {
	return c.adapter.GetString(ctx, name)
}

func Register(c Config, h *http.Client) (Client, error) {
	if c.Environment != "dev" && c.Environment != "prod" {
		return Client{}, nil
	}
	return Client{adapter: client.New(c.Region, c.KeyID, c.KeySecret, h)}, nil
}
