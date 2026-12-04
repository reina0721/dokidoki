package smtpconfig

import (
	"context"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
)

type Settings struct {
	Budget   dependency.Policy
	Host     string `env:"SMTP_ENDPOINT"`
	Port     string `env:"SMTP_PORT"`
	Username string `env:"SMTP_USER_NAME"`
	Password string `env:"SMTP_PASSWORD"`
	From     string `env:"DOKIDOKI_EMAIL_SENDER_ADDRESS"`
}

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	var v Settings
	v.Host, _ = s.Lookup("SMTP_ENDPOINT")
	v.Port, _ = s.Lookup("SMTP_PORT")
	v.Username, _ = s.Lookup("SMTP_USER_NAME")
	v.Password, _ = s.Lookup("SMTP_PASSWORD")
	v.From, _ = s.Lookup("DOKIDOKI_EMAIL_SENDER_ADDRESS")
	if v.From == "" {
		v.From, _ = s.Lookup("*_EMAIL_SENDER_ADDRESS")
	}
	budget, err := dependency.LoadPolicy(s, "EMAIL_DELIVERY_DEPENDENCY_POLICY", "DEPENDENCY_SMTP_POLICY")
	v.Budget = budget
	return v, err
}
