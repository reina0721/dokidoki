package devices

import (
	"context"

	gonanoid "github.com/matoous/go-nanoid/v2"
	factorhttp "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/http"
	"golang.org/x/crypto/bcrypt"
)

func factorRecoveryCodes() (*factorhttp.FactorResult, []string, string, error) {
	const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	recovery, err := gonanoid.Generate(alphabet, 24)
	if err != nil {
		return nil, nil, "", err
	}
	recoveryHash, err := bcrypt.GenerateFromPassword([]byte(recovery), 8)
	if err != nil {
		return nil, nil, "", err
	}
	result := &factorhttp.FactorResult{Recovery: recovery}
	var hashes []string
	seen := map[string]bool{}
	for len(result.Backup) < 5 {
		code, err := gonanoid.Generate(alphabet, 6)
		if err != nil {
			return nil, nil, "", err
		}
		if seen[code] {
			continue
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(code), 8)
		if err != nil {
			return nil, nil, "", err
		}
		seen[code] = true
		hashes = append(hashes, string(hash))
		result.Backup = append(result.Backup, code)
	}
	return result, hashes, string(recoveryHash), nil
}
func (s *Actions) DeleteFactor(ctx context.Context, in factorhttp.FactorInput, isTOTP bool) factorhttp.FactorResponse {
	label := "用户删除 Email 2FA"
	code := in.Code
	if isTOTP {
		label = "已登录用户通过密码和 TOTP 验证码删除身份验证器"
		code = in.OTP
	}
	fail := func(reason string) factorhttp.FactorResponse {
		return factorhttp.FactorResponse{Message: label + "失败，" + reason}
	}
	if in.PasswordHash == "" || code == "" {
		return fail("参数不合法")
	}
	a, err := s.Devices.Session(ctx, in.UUID, in.Token)
	if err != nil {
		return fail("用户校验未通过")
	}
	expected := "email"
	if isTOTP {
		expected = "totp"
	}
	if a.Type != expected {
		return fail("当前身份验证方式不匹配")
	}
	if bcrypt.CompareHashAndPassword([]byte(a.Password), []byte(in.PasswordHash)) != nil {
		return fail("密码错误")
	}
	if isTOTP {
		p, err := s.CheckTOTP(ctx, a.UUID, "", code, true, false)
		if err != nil {
			return fail("验证失败或验证码错误")
		}
		err = s.Devices.DisableTOTP(ctx, a, in.Token, p, s.Now)
		if err != nil {
			return fail("删除失败")
		}
		return factorhttp.FactorResponse{Success: true, Message: "删除 TOTP 身份验证器成功"}
	}
	challenge, err := s.CheckEmail(ctx, true, a.UUID, code, "delete-email-2fa")
	if err != nil {
		return fail("验证失败或验证码错误")
	}
	err = s.Devices.DisableEmail(ctx, a, in.Token, challenge, s.Now)
	if err != nil {
		return fail("关闭失败")
	}
	return factorhttp.FactorResponse{Success: true, Message: "用户删除 Email 2FA 成功"}
}
