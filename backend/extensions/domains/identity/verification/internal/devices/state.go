package devices

import (
	"context"
	"io"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	factorhttp "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/proof"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
)

type AccountPasswords interface {
	Compare(context.Context, string, string) error
}

type Actions struct {
	Random    entropy.Generator
	Bytes     io.Reader
	Passwords AccountPasswords
	Admission admission.Policy
	*proof.Service
	Devices Repository
}
type Repository interface {
	AccountByEmail(context.Context, string) (store.FactorAccount, error)
	Session(context.Context, string, string) (store.FactorAccount, error)
	EnabledTOTP(context.Context, string) (store.TOTPDevice, error)
	HasEnabledTOTP(context.Context, string) (bool, error)
	SavePendingTOTP(context.Context, string, string, string, int64) error
	EnableEmail(context.Context, string, string, int64) error
	ConfirmTOTP(context.Context, string, string, store.TOTPDevice, []string, string, int64) error
	DisableTOTP(context.Context, store.FactorAccount, string, store.VerifiedTOTP, func() time.Time) error
	DisableEmail(context.Context, store.FactorAccount, string, store.EmailChallenge, func() time.Time) error
}

func (s *Actions) FactorState(ctx context.Context, in factorhttp.FactorInput, byEmail bool) (resp factorhttp.FactorResponse) {
	outcome := transport.BusinessFailure
	defer func() { factorhttp.Report(ctx, resp.Success, outcome) }()
	resp = factorhttp.FactorResponse{Have2FA: new(false)}
	var a store.FactorAccount
	var err error
	if byEmail {
		if in.Email == "" {
			resp.Message = "通过 Email 检查用户是否已开启 2FA 身份验证器失败，邮箱为空"
			return resp
		}
		a, err = s.Devices.AccountByEmail(ctx, strings.ToLower(in.Email))
		resp.Message = "通过 Email 检查用户是否已开启 2FA 身份验证器失败，未找到用户数据"
	} else {
		a, err = s.Devices.Session(ctx, in.UUID, in.Token)
		resp.Message = "通过 UUID 检查用户是否已开启 2FA 身份验证器失败，非法用户"
	}
	if err != nil {
		outcome = transport.Failure(proof.FromStore(err))
		return resp
	}
	if a.UUID == "" {
		return resp
	}
	resp.Success = true
	resp.Message = "用户未开启 2FA"
	if a.Type != "email" && a.Type != "totp" {
		return resp
	}
	if a.Type == "totp" {
		d, err := s.Devices.EnabledTOTP(ctx, a.UUID)
		if err != nil {
			// The account declares an enabled TOTP factor, so a missing device is inconsistent data.
			outcome = transport.Failure(err)
			resp.Success = false
			resp.Message = "获取 TOTP 身份验证器失败"
			return resp
		}
		resp.Created = &d.Created
		resp.Message = "用户已开启 TOTP 2FA"
	} else {
		resp.Message = "用户已开启 Email 2FA"
	}
	resp.Type = a.Type
	resp.Have2FA = new(true)
	return resp
}
