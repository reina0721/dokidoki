package devices

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	factorhttp "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/http"
)

type proofs struct {
	api.Codes
	devices *Actions
}

func NewProofs(devices *Actions) api.Proofs {
	return &proofs{Codes: devices.Service, devices: devices}
}

func (p *proofs) FactorState(ctx context.Context, uuid, token, email string, byEmail bool) (bool, string, *bool, string, *int64) {
	result := p.devices.FactorState(ctx, factorhttp.FactorInput{UUID: uuid, Token: token, Email: email}, byEmail)
	return result.Success, result.Message, result.Have2FA, result.Type, result.Created
}
