package deployment

import (
	"context"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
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
	budget, err := dependency.LoadPolicy(s, "SECRET_READ_DEPENDENCY_POLICY", "DEPENDENCY_AWSSECRETS_POLICY")
	if err != nil {
		return Config{}, err
	}
	return Config{Region: region, KeyID: id, KeySecret: secret, Budget: budget}, ctx.Err()
}
