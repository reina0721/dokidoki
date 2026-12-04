package client

import (
	"context"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
)

type Config struct {
	Region, KeyID, KeySecret string
	Bindings                 secrets.Bindings
	Budget                   dependency.Policy
}

func Load(ctx context.Context, s configport.Section) (Config, error) {
	bindings, err := secrets.LoadBindings(s)
	if err != nil {
		return Config{}, err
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
	if present || legacy {
		const staging secrets.Resource = "console.staging-backend"
		if mapped, ok := bindings[staging]; ok && mapped != physical {
			return Config{}, &configport.FieldError{Field: "SECRET_RESOURCE_BINDINGS"}
		}
		bindings[staging] = physical
	}
	budget, err := dependency.LoadPolicy(s, "SECRET_READ_DEPENDENCY_POLICY", "DEPENDENCY_AWSSECRETS_POLICY")
	if err != nil {
		return Config{}, err
	}
	return Config{Region: region, KeyID: id, KeySecret: secret, Bindings: bindings, Budget: budget}, ctx.Err()
}
