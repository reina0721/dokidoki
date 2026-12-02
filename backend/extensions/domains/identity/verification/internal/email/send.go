package email

import (
	"context"
	"strings"
	"time"

	gonanoid "github.com/matoous/go-nanoid/v2"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	factorhttp "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/http"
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

func (s *Sender) SendCode(ctx context.Context, in factorhttp.FactorInput, bound bool) (resp factorhttp.SendCodeResponse) {
	outcome := transport.BusinessFailure
	defer func() { factorhttp.Report(ctx, resp.Success, outcome) }()
	prefix := "发送通用邮箱验证码"
	scenario := "SendGeneralEmailVerificationCode"
	owner := strings.ToLower(in.Email)
	to := in.Email
	limits := s.Limits.Email
	if bound {
		resp.Other = new(false)
		prefix = "发送通用 2FA 邮箱验证码"
		scenario = "SendGeneral2FAEmailVerificationCode"
		limits = s.Limits.FactorEmail
	}
	resp.Message = prefix + "失败，参数不合法"
	if in.Purpose == "" || in.Purpose == "unknown" || (!bound && !s.Challenges.ValidEmail(in.Email)) {
		return resp
	}
	var subject admission.Subject
	if bound || (in.UUID != "" && in.Token != "") {
		a, err := s.Challenges.Session(ctx, in.UUID, in.Token)
		if err != nil {
			outcome = transport.Failure(proof.FromStore(err))
			resp.Message = prefix + "失败，用户校验未通过"
			return resp
		}
		if s.Admission != nil {
			subject = admission.VerifiedUUID(a.UUID)
		}
		if bound {
			if a.Type == "totp" {
				resp.Other = new(true)
				resp.Message = prefix + "失败，用户使用的非邮箱 2FA"
				return resp
			}
			if a.Email == "" || a.Type == "" {
				resp.Message = prefix + "失败，用户邮箱或 2FA 类型不存在"
				return resp
			}
			owner, to = a.UUID, a.Email
		}
	}
	if !admission.AllowOrigin(ctx, s.Admission, admission.Mail) {
		return resp
	}
	release, allowed := admission.Begin(ctx, s.Admission, admission.Mail, subject)
	if !allowed {
		resp.Message = prefix + "失败，操作过于频繁，请稍后再试"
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
		outcome = transport.Failure(err)
		resp.Message = prefix + "失败"
		return resp
	}
	mail, err := s.Templates.RenderMail(in.Language.Or(in.Locale), scenario, code, limits.TTL, s.ExpiryCopy == "v2")
	if err != nil {
		outcome = transport.Failure(err)
		resp.Message = prefix + "失败，获取邮件模板失败"
		return resp
	}
	if s.Mailer == nil {
		outcome = transport.DependencyFailure
		resp.Message = prefix + "失败，邮件发送失败"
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
		outcome = transport.Failure(proof.FromStore(err))
		resp.Message = prefix + "失败，存储验证码失败"
	case resp.MaxAttempts:
		resp.Message = prefix + "失败，已达今日验证上限，请明日再试"
	case resp.MaxSends:
		resp.Message = prefix + "失败，已达今日创建上限，请明日再试"
	case resp.Cooling:
		resp.Message = prefix + "失败，操作过于频繁，请稍后再试"
	case receipt == nil || receipt.Restore == nil || (s.Deliveries != nil && (receipt.Finish == nil || receipt.Resolve == nil)):
		outcome = transport.DependencyFailure
		resp.Message = prefix + "失败，存储验证码失败"
	default:
		sendErr, restoreErr := s.deliver(ctx, to, mail, receipt)
		if sendErr != nil {
			outcome = transport.Failure(sendErr)
			resp.Message = prefix + "失败，邮件发送失败"
			if restoreErr != nil {
				outcome = transport.Failure(restoreErr)
				resp.Message = prefix + "失败，邮件发送和状态恢复失败"
			}
			return resp
		}
		resp.Success = true
		resp.Message = prefix + "成功"
	}
	return resp
}
