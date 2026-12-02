package webpolicy

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/api"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/ingress"
)

type AdmissionSettings = ingress.Settings

func LoadAdmission(ctx context.Context, s config.Section) (AdmissionSettings, error) {
	return ingress.Load(ctx, s)
}

func RegisterAdmission(s AdmissionSettings, obs telemetry.Observer) (admission.Policy, api.RequestSource, error) {
	return BindAdmissionClock(s, obs, nil)
}

func BindAdmissionClock(s AdmissionSettings, obs telemetry.Observer, source clock.Source) (admission.Policy, api.RequestSource, error) {
	p := ingress.NewWithClock(s, obs, source)
	return p, p, nil
}
