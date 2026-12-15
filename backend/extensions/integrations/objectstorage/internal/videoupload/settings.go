package videoupload

import (
	"context"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const Namespace = "integrations.videoupload"

type Settings struct {
	Budget   dependency.Policy
	Endpoint string
	Token    string
}

type DynamicSettings struct {
	Endpoint    string `json:"endpoint"`
	BearerToken string `json:"bearer_token"`
}

func (s Settings) Dynamic() DynamicSettings {
	return DynamicSettings{
		Endpoint:    s.Endpoint,
		BearerToken: s.Token,
	}
}

func applyDynamic(base Settings, d DynamicSettings) Settings {
	out := base
	out.Endpoint = d.Endpoint
	out.Token = d.BearerToken
	return out
}

func SchemaSpec() runtimecfg.SchemaSpec {
	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     Namespace,
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "endpoint",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "videoupload",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.videoupload.endpoint",
			},
			{
				Key:            "bearer_token",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Sensitive:      true,
				Group:          "videoupload",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.videoupload.bearer_token",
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
	endpoint, _ := s.Lookup("VIDEO_UPLOAD_ENDPOINT")
	token, _ := s.Lookup("VIDEO_UPLOAD_BEARER_TOKEN")
	budget, err := dependency.LoadPolicy(s, "VIDEO_UPLOAD_DEPENDENCY_POLICY")
	return Settings{Endpoint: endpoint, Token: token, Budget: budget}, err
}
