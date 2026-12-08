package smtpconfig

import (
	"context"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const Namespace = "integrations.maildelivery"

type Settings struct {
	Budget   dependency.Policy
	Host     string
	Port     string
	Username string
	Password string
	From     string
}

type DynamicSettings struct {
	Host     string `json:"host"`
	Port     string `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
	From     string `json:"from"`
}

func (s Settings) Dynamic() DynamicSettings {
	return DynamicSettings{
		Host:     s.Host,
		Port:     s.Port,
		Username: s.Username,
		Password: s.Password,
		From:     s.From,
	}
}

func (s Settings) ApplyDynamic(d DynamicSettings) Settings {
	out := s
	out.Host = strings.TrimSpace(d.Host)
	out.Port = strings.TrimSpace(d.Port)
	out.Username = strings.TrimSpace(d.Username)
	out.Password = d.Password
	out.From = strings.TrimSpace(d.From)
	return out
}

func SchemaSpec() runtimecfg.SchemaSpec {
	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     Namespace,
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "host",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "smtp",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.maildelivery.host",
			},
			{
				Key:            "port",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "smtp",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.maildelivery.port",
			},
			{
				Key:            "username",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "smtp",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.maildelivery.username",
			},
			{
				Key:            "password",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Sensitive:      true,
				Group:          "smtp",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.maildelivery.password",
			},
			{
				Key:            "from",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "smtp",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.maildelivery.from",
			},
		},
	}
}

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	if s == nil {
		return Settings{}, nil
	}
	var v Settings
	v.Host, _ = s.Lookup("MAIL_DELIVERY_HOST")
	v.Port, _ = s.Lookup("MAIL_DELIVERY_PORT")
	v.Username, _ = s.Lookup("MAIL_DELIVERY_USER")
	v.Password, _ = s.Lookup("MAIL_DELIVERY_PASSWORD")
	v.From, _ = s.Lookup("MAIL_FROM_ADDRESS")
	budget, err := dependency.LoadPolicy(s, "EMAIL_DELIVERY_DEPENDENCY_POLICY")
	v.Budget = budget
	return v, err
}
