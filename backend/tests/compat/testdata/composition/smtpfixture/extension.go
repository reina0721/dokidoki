package smtpfixture

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/mail"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/composition/state"
)

func Register() (port.Deliverer, error) { return &state.Deliveries, nil }
