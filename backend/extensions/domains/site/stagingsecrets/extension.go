package stagingsecrets

import (
	"context"
	"net/http"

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

type Ports struct {
	Reader api.Reader
	Guard  Protection
	JSON   JSON
}

func RegisterHTTP(cfg Config, routes transport.Routes, deps Ports) error {
	const path = "/secret/getStgEnvBackEndSecret"
	const id = "GET " + path
	return routes.AddRoute(transport.Route{ID: id, Method: http.MethodGet, Path: path, OperationOwner: "secrets", OperationName: id, Handle: endpoint.Handler(read.New(cfg.Environment, cfg.Name, deps.Reader), deps.Guard, deps.JSON)})
}
