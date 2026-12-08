package leafswap

import (
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type Input struct {
	Routes transport.Routes
}

func Bind(in Input) error {
	return in.Routes.AddRoute(transport.Route{
		ID:             "GET /swap-probe",
		Method:         http.MethodGet,
		Path:           "/swap-probe",
		OperationOwner: "leafswap",
		OperationName:  "GET /swap-probe",
		Handle: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}),
	})
}
