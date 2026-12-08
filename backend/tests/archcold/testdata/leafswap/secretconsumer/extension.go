package secretconsumer

import (
	"io"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type Input struct {
	Secrets secrets.Reader
	Routes  transport.Routes
}

func Bind(in Input) error {
	return in.Routes.AddRoute(transport.Route{
		ID:             "GET /secret-check",
		Method:         http.MethodGet,
		Path:           "/secret-check",
		OperationOwner: "secretconsumer",
		OperationName:  "GET /secret-check",
		Handle: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			txt, err := in.Secrets.ReadResource(r.Context(), secrets.Resource("console.staging-backend"))
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, txt.Value)
		}),
	})
}
