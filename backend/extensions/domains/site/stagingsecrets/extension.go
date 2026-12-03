package stagingsecrets

import (
	"context"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/stagingsecrets/api"
	endpoint "github.com/reina0721/dokidoki/backend/extensions/domains/site/stagingsecrets/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/stagingsecrets/internal/read"
)

type Config struct{ Environment, Name string }

func Load(ctx context.Context, s configport.Section) (Config, error) {
	mode, ok := s.Lookup("SERVER_ENV")
	if !ok {
		mode = "dev"
	}
	name, _ := s.Lookup("AWS_SECRET_NAME")
	return Config{mode, name}, ctx.Err()
}

type Protection = endpoint.Guard
type JSON = endpoint.JSON

type HTTPInputs struct {
	Settings  Config
	Routes    transport.Routes
	Secrets   api.Reader
	Decisions Protection
	JSON      JSON
	Audit     audit.Recorder
	Admission admission.Policy
}

func BindAdmission(in HTTPInputs) error {
	const path = "/secret/getStgEnvBackEndSecret"
	const id = "GET " + path
	return in.Routes.AddRoute(transport.Route{ID: id, Method: http.MethodGet, Path: path, OperationOwner: "secrets", OperationName: id, Handle: endpoint.AdmittedHandler(read.New(in.Settings.Environment, in.Settings.Name, in.Secrets), in.Decisions, in.JSON, in.Audit, in.Admission)})
}
