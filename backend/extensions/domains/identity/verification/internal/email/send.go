package email

import (
	"context"
	"strings"
	"time"

	gonanoid "github.com/matoous/go-nanoid/v2"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/action"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/maillocale"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/proof"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
)

type Repository interface {
	ValidEmail(string) bool
	Session(context.Context, string, string) (store.FactorAccount, error)
	ReserveEmail(context.Context, store.EmailReservationInput, func() time.Time, func(store.EmailChallenge, time.Time) (int, int, bool)) (func(context.Context) error, error)
}
type DeliveryRepository interface {
	ReserveDelivery(context.Context, store.EmailReservationInput, func() time.Time, func(store.EmailChallenge, time.Time) (int, int, bool)) (*store.DeliveryReservation, error)
}

type Templates interface {
	RenderMail(language maillocale.Choice, scenario, code string, ttl time.Duration, effectiveExpiry bool) (api.Email, error)
}
type Sender struct {
	Random     entropy.Generator
	Admission  admission.Policy
	Challenges Repository
	Deliveries DeliveryRepository
	*proof.Service
	Templates  Templates
	Mailer     api.Mailer
	ExpiryCopy string
}

func (s *Sender) SendCode(ctx context.Context, in action.Input, bound bool) (resp action.Delivery) {
	outcome := fault.Rejected
	var cause error
	defer func() { resp.Disposition, resp.Cause = outcome, cause }()
	scenario := "SendGeneralEmailVerificationCode"
	owner := strings.ToLower(in.Email)
	to := in.Email
	limits := s.Limits.Email
	if bound {
		scenario = "SendGeneral2FAEmailVerificationCode"
		limits = s.Limits.FactorEmail
	}
	resp.Code = action.InvalidSend
	if in.Purpose == "" || in.Purpose == "unknown" || (!bound && !s.Challenges.ValidEmail(in.Email)) {
		return resp
	}
	var subject admission.Subject
	if bound || (in.UUID != "" && in.Token != "") {
		a, err := s.Challenges.Session(ctx, in.UUID, in.Token)
		if err != nil {
			cause = proof.FromStore(err)
			outcome = fault.Classify(cause)
			resp.Code = action.MailSessionFailed
			return resp
		}
		if s.Admission != nil {
			subject = admission.VerifiedUUID(a.UUID)
		}
		if bound {
			if a.Type == "totp" {
				resp.Code = action.OtherFactor
				return resp
			}
			if a.Email == "" || a.Type == "" {
				resp.Code = action.MailAccountIncomplete
				return resp
			}
			owner, to = a.UUID, a.Email
		}
	}
	if !admission.AllowOrigin(ctx, s.Admission, admission.Mail) {
		resp.Code = action.SendOriginDenied
		return resp
	}
	release, allowed := admission.Begin(ctx, s.Admission, admission.Mail, subject)
	if !allowed {
		resp.Code = action.SendBusy
		return resp
	}
	defer release()
	if in.Template != nil {
		scenario = *in.Template
	}
	random := s.Random
	if random == nil {
		random = entropy.GenerateFunc(gonanoid.Generate)
	}
	code, err := random.Generate("0123456789", 6)
	if err != nil {
		cause = err
		outcome = fault.Classify(cause)
		resp.Code = action.CodeGenerationFailed
		return resp
	}
	mail, err := s.Templates.RenderMail(in.Language.Or(in.Locale), scenario, code, limits.TTL, s.ExpiryCopy == "v2")
	if err != nil {
		cause = err
		outcome = fault.Classify(cause)
		resp.Code = action.TemplateFailed
		return resp
	}
	if s.Mailer == nil {
		outcome = fault.Dependency
		resp.Code = action.MailerMissing
		return resp
	}
	reservation := store.EmailReservationInput{Bound: bound, Owner: owner, Email: in.Email, Purpose: in.Purpose, Actor: in.UUID, Code: code}
	receipt, err := s.reserve(ctx, reservation, func(previous store.EmailChallenge, now time.Time) (int, int, bool) {
		resp.Cooling, resp.MaxSends, resp.MaxAttempts = false, false, false
		sends, attempts := sendCounts(previous, now, limits, &resp)
		return sends, attempts, !resp.Cooling && !resp.MaxSends && !resp.MaxAttempts
	})
	switch {
	case err != nil:
		cause = proof.FromStore(err)
		outcome = fault.Classify(cause)
		resp.Code = action.ReservationFailed
	case resp.MaxAttempts:
		resp.Code = action.AttemptsExceeded
	case resp.MaxSends:
		resp.Code = action.SendsExceeded
	case resp.Cooling:
		resp.Code = action.Cooldown
	case receipt == nil || receipt.Restore == nil || (s.Deliveries != nil && (receipt.Finish == nil || receipt.Resolve == nil)):
		outcome = fault.Dependency
		resp.Code = action.InvalidReservation
	default:
		sendErr, restoreErr := s.deliver(ctx, to, mail, receipt)
		if sendErr != nil {
			cause = sendErr
			outcome = fault.Classify(cause)
			resp.Code = action.DeliveryFailed
			if restoreErr != nil {
				cause = restoreErr
				outcome = fault.Classify(cause)
				resp.Code = action.RestoreFailed
			}
			return resp
		}
		resp.Code = action.Sent
	}
	return resp
}
