package dataexport

import (
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/api"
	endpoint "github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/internal/service"
)

type Guard = endpoint.Guard
type AccountDirectory = endpoint.AccountDirectory

type HTTPInputs struct {
	Decisions Guard
	Responder transport.Responder
	Store     api.Store
	Accounts  AccountDirectory
	Enqueuer  jobs.Enqueuer
	Objects   objectstore.Store
	Admission admission.Policy
	Audit     audit.Recorder
	Clock     clock.Source
	Random    io.Reader
	Routes    transport.Routes
}

func BindHTTP(in HTTPInputs) error {
	svc := service.Service{
		Store:     in.Store,
		Enqueuer:  in.Enqueuer,
		Objects:   in.Objects,
		Admission: in.Admission,
		Audit:     in.Audit,
		Clock:     in.Clock,
		Random:    in.Random,
	}
	return endpoint.RegisterWithAdmin(in.Routes, svc, in.Decisions, in.Responder, in.Accounts)
}
