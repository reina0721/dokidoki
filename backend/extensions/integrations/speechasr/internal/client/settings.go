package client

import (
	"context"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "integrations.speechasr"

	DriverDisabled = "disabled"
	DriverHTTP     = "http"
	DriverCLI      = "cli"
	DriverSandbox  = "sandbox"

	DefaultHTTPModel = "whisper-1"
)

type Settings struct {
	Driver       string
	HTTPEndpoint string
	HTTPAPIKey   string
	Model        string
	CLIBin       string
	CLIModelPath string
	Budget       dependency.Policy
}

type DynamicSettings struct {
	Driver       string `json:"driver"`
	HTTPEndpoint string `json:"http_endpoint"`
	HTTPAPIKey   string `json:"http_api_key"`
	Model        string `json:"model"`
	CLIBin       string `json:"cli_bin"`
	CLIModelPath string `json:"cli_model_path"`
}

func (s Settings) Dynamic() DynamicSettings {
	driver := s.Driver
	if driver == "" {
		driver = DriverDisabled
	}
	return DynamicSettings{
		Driver:       driver,
		HTTPEndpoint: s.HTTPEndpoint,
		HTTPAPIKey:   s.HTTPAPIKey,
		Model:        s.Model,
		CLIBin:       s.CLIBin,
		CLIModelPath: s.CLIModelPath,
	}
}

func applyDynamic(base Settings, d DynamicSettings) Settings {
	out := base
	driver := strings.ToLower(strings.TrimSpace(d.Driver))
	if driver == "" {
		driver = DriverDisabled
	}
	out.Driver = driver
	out.HTTPEndpoint = strings.TrimSpace(d.HTTPEndpoint)
	out.HTTPAPIKey = strings.TrimSpace(d.HTTPAPIKey)
	out.Model = strings.TrimSpace(d.Model)
	out.CLIBin = strings.TrimSpace(d.CLIBin)
	out.CLIModelPath = strings.TrimSpace(d.CLIModelPath)
	return out
}

func SchemaSpec() runtimecfg.SchemaSpec {
	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     Namespace,
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "driver",
				Type:           runtimecfg.TypeString,
				Default:        DriverDisabled,
				Enum:           []string{DriverDisabled, DriverHTTP, DriverCLI, DriverSandbox},
				Group:          "asr",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.speechasr.driver",
			},
			{
				Key:            "http_endpoint",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "asr",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.speechasr.http_endpoint",
			},
			{
				Key:            "http_api_key",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Sensitive:      true,
				Group:          "asr",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.speechasr.http_api_key",
			},
			{
				Key:            "model",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "asr",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.speechasr.model",
			},
			{
				Key:            "cli_bin",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "asr",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.speechasr.cli_bin",
			},
			{
				Key:            "cli_model_path",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "asr",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.speechasr.cli_model_path",
			},
		},
	}
}

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	if s == nil {
		return Settings{Driver: DriverDisabled}, nil
	}

	driver := DriverDisabled
	if raw, ok := s.Lookup("ASR_DRIVER"); ok {
		if trimmed := strings.ToLower(strings.TrimSpace(raw)); trimmed != "" {
			switch trimmed {
			case DriverDisabled, DriverHTTP, DriverCLI, DriverSandbox:
				driver = trimmed
			default:
				return Settings{}, configport.InvalidField(s, "ASR_DRIVER")
			}
		}
	}

	endpoint, _ := s.Lookup("ASR_HTTP_ENDPOINT")
	apiKey, _ := s.Lookup("ASR_HTTP_API_KEY")
	model, _ := s.Lookup("ASR_MODEL")
	cliBin, _ := s.Lookup("ASR_CLI_BIN")
	cliModelPath, _ := s.Lookup("ASR_CLI_MODEL_PATH")

	budget, err := dependency.LoadPolicy(s, "ASR_DEPENDENCY_POLICY")
	if err != nil {
		return Settings{}, err
	}

	return Settings{
		Driver:       driver,
		HTTPEndpoint: strings.TrimSpace(endpoint),
		HTTPAPIKey:   strings.TrimSpace(apiKey),
		Model:        strings.TrimSpace(model),
		CLIBin:       strings.TrimSpace(cliBin),
		CLIModelPath: strings.TrimSpace(cliModelPath),
		Budget:       budget,
	}, nil
}
