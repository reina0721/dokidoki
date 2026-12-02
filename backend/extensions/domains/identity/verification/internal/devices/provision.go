package devices

import (
	"cmp"
	"context"
	"net/url"
	"strings"

	"github.com/pquerna/otp/totp"
	factorhttp "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/http"
)

func (s *Actions) CreateFactor(ctx context.Context, in factorhttp.FactorInput, isTOTP bool) factorhttp.FactorResponse {
	resp := factorhttp.FactorResponse{IsExists: new(false)}
	a, err := s.Devices.Session(ctx, in.UUID, in.Token)
	label := "Email"
	if isTOTP {
		label = "TOTP"
	}
	resp.Message = "创建 " + label + " 身份验证器失败，非法用户"
	if err != nil {
		return resp
	}
	if a.Type == "email" || a.Type == "totp" {
		resp.IsExists = new(true)
		resp.ExistingType = a.Type
		resp.Message = "创建 " + label + " 身份验证器失败，已开启 " + strings.ToUpper(a.Type) + " 2FA"
		return resp
	}
	now := s.Now().UnixMilli()
	if isTOTP {
		enabled, err := s.Devices.HasEnabledTOTP(ctx, a.UUID)
		if err != nil {
			resp.Message = "创建 TOTP 身份验证器失败，验证器唯一检查失败"
			return resp
		}
		if enabled {
			resp.IsExists = new(true)
			resp.ExistingType = "totp"
			resp.Message = "创建 TOTP 身份验证器失败，数据库中已经存储了一个启用的身份验证器"
			return resp
		}
		key, err := totp.Generate(totp.GenerateOpts{Issuer: "DokiDoki", AccountName: cmp.Or(a.Email, a.UUID, "DokiDoki"), SecretSize: 20})
		if err != nil {
			resp.Message = "创建 TOTP 身份验证器失败"
			return resp
		}
		secret := key.Secret()
		uri := "otpauth://totp/" + url.PathEscape("DokiDoki:"+a.Email) + "?" + url.Values{"secret": {secret}, "issuer": {"DokiDoki"}}.Encode()
		err = s.Devices.SavePendingTOTP(ctx, a.UUID, secret, uri, now)
		if err != nil {
			resp.Message = "创建 TOTP 身份验证器失败，保存数据失败"
			return resp
		}
		resp.Result = &factorhttp.FactorResult{OTPAuth: uri}
	} else {
		if a.EmailLower == "" {
			resp.Message = "创建 Email 2FA 身份验证器失败，未找到邮箱"
			return resp
		}
		if err := s.Devices.EnableEmail(ctx, a.UUID, in.Token, now); err != nil {
			resp.Message = "创建 Email 2FA 身份验证器失败，保存数据失败"
			return resp
		}
		resp.Result = &factorhttp.FactorResult{Email: a.Email, EmailLower: a.EmailLower}
	}
	resp.Success = true
	resp.Message = "创建 " + label + " 身份验证器成功"
	return resp
}
func (s *Actions) ConfirmTOTP(ctx context.Context, in factorhttp.FactorInput) factorhttp.FactorResponse {
	resp := factorhttp.FactorResponse{Message: "确认绑定 TOTP 设备失败，非法用户"}
	a, err := s.Devices.Session(ctx, in.UUID, in.Token)
	if err != nil {
		return resp
	}
	resp.Message = "确认绑定 TOTP 设备失败，验证失败"
	if in.OTPAuth == "" || a.Type == "email" || a.Type == "totp" {
		return resp
	}
	p, err := s.CheckTOTP(ctx, a.UUID, in.OTPAuth, in.OTP, false, false)
	if err != nil {
		return resp
	}
	result, hashes, recovery, err := factorRecoveryCodes()
	if err != nil {
		return resp
	}
	now := s.Now().UnixMilli()
	err = s.Devices.ConfirmTOTP(ctx, a.UUID, in.Token, p.Device, hashes, recovery, now)
	if err != nil {
		resp.Message = "确认绑定 TOTP 设备失败，更新失败"
		return resp
	}
	return factorhttp.FactorResponse{Success: true, Message: "已绑定 TOTP 设备", Result: result}
}
