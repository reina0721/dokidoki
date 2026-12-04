package smtpfixture

import (
	"context"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/composition/state"
)

type Mailer interface {
	SendVerificationResult(context.Context, string, string, string) (string, error)
}

func Register() (Mailer, error) { return &state.Deliveries, nil }
