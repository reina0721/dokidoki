package email

import (
	"context"
	"strings"
	"time"

	gonanoid "github.com/matoous/go-nanoid/v2"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	factorhttp "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/mailcopy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/proof"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
)

type Repository interface {
	ValidEmail(string) bool
	Session(context.Context, string, string) (store.FactorAccount, error)
	ReserveEmail(context.Context, store.EmailReservationInput, func() time.Time, func(store.EmailChallenge, time.Time) (int, int, bool)) (func(context.Context) error, error)
}
type Sender struct {
	Challenges Repository
	*proof.Service
	Templates *mailcopy.Catalog
	Mailer    api.Mailer
}

func (s *Sender) SendCode(ctx context.Context, in factorhttp.FactorInput, bound bool) factorhttp.SendCodeResponse {
	resp := factorhttp.SendCodeResponse{}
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
	if bound || (in.UUID != "" && in.Token != "") {
		a, err := s.Challenges.Session(ctx, in.UUID, in.Token)
		if err != nil {
			resp.Message = prefix + "失败，用户校验未通过"
			return resp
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
	if in.Template != nil {
		scenario = *in.Template
	}
	code, err := gonanoid.Generate("0123456789", 6)
	if err != nil {
		resp.Message = prefix + "失败"
		return resp
	}
	mail, err := s.Templates.RenderVerificationEmail(in.Locale, scenario, code)
	if err != nil {
		resp.Message = prefix + "失败，获取邮件模板失败"
		return resp
	}
	if s.Mailer == nil {
		resp.Message = prefix + "失败，邮件发送失败"
		return resp
	}
	reservation := store.EmailReservationInput{Bound: bound, Owner: owner, Email: in.Email, Purpose: in.Purpose, Actor: in.UUID, Code: code}
	restore, err := s.Challenges.ReserveEmail(ctx, reservation, s.Now, func(previous store.EmailChallenge, now time.Time) (int, int, bool) {
		resp.Cooling, resp.MaxSends, resp.MaxAttempts = false, false, false
		sends, attempts := sendCounts(previous, now, limits, &resp)
		return sends, attempts, !resp.Cooling && !resp.MaxSends && !resp.MaxAttempts
	})
	switch {
	case err != nil:
		resp.Message = prefix + "失败，存储验证码失败"
	case resp.MaxAttempts:
		resp.Message = prefix + "失败，已达今日验证上限，请明日再试"
	case resp.MaxSends:
		resp.Message = prefix + "失败，已达今日创建上限，请明日再试"
	case resp.Cooling:
		resp.Message = prefix + "失败，操作过于频繁，请稍后再试"
	case restore == nil:
		resp.Message = prefix + "失败，存储验证码失败"
	default:
		// Delivery occurs once, after the retryable reservation transaction commits.
		if err := s.Mailer.SendVerification(ctx, to, mail.Subject, mail.HTML); err != nil {
			undo, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			resp.Message = prefix + "失败，邮件发送失败"
			if err := restore(undo); err != nil {
				resp.Message = prefix + "失败，邮件发送和状态恢复失败"
			}
			return resp
		}
		resp.Success = true
		resp.Message = prefix + "成功"
	}
	return resp
}
