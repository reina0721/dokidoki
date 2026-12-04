package smtpconfig

import (
	"context"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
)

type SMTP struct {
	Budget   dependency.Policy
	Host     string `env:"SMTP_ENDPOINT"`
	Port     string `env:"SMTP_PORT"`
	Username string `env:"SMTP_USER_NAME"`
	Password string `env:"SMTP_PASSWORD"`
	From     string `env:"DOKIDOKI_EMAIL_SENDER_ADDRESS"`
}

func Load(ctx context.Context, s configport.Section) (SMTP, error) {
	if err := ctx.Err(); err != nil {
		return SMTP{}, err
	}
	var v SMTP
	v.Host, _ = s.Lookup("SMTP_ENDPOINT")
	v.Port, _ = s.Lookup("SMTP_PORT")
	v.Username, _ = s.Lookup("SMTP_USER_NAME")
	v.Password, _ = s.Lookup("SMTP_PASSWORD")
	legacy, oldSet := s.Lookup("DOKIDOKI_EMAIL_SENDER_ADDRESS")
	suffix, suffixSet := s.Lookup("*_EMAIL_SENDER_ADDRESS")
	v.From = legacy
	if legacy == "" {
		v.From = suffix
	}
	current, set := s.Lookup("MAIL_FROM_ADDRESS")
	if set {
		// A present empty suffix denotes disagreement only for a deployment
		// that selected and supplied the new key. The old file remains usable.
		if (v.From != "" && current != v.From) || (v.From == "" && oldSet && current != "") || (!oldSet && suffixSet && suffix == "") {
			return SMTP{}, &configport.FieldError{Field: "MAIL_FROM_ADDRESS"}
		}
		v.From = current
	}
	return v, nil
}
