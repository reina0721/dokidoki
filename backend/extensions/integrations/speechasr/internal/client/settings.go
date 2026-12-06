package client

import (
	"context"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
)

const (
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

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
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
