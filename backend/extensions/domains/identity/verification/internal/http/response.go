package factorhttp

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/action"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

// Report records the disposition selected by the completed verification use case.
func Report(ctx context.Context, success bool, outcome transport.Result) {
	if success {
		outcome = transport.Succeeded
	}
	transport.ReportResult(ctx, outcome)
}

type FactorResponse struct {
	Success      bool          `json:"success"`
	Message      string        `json:"message"`
	IsExists     *bool         `json:"isExists,omitempty"`
	ExistingType string        `json:"existsAuthenticatorType,omitempty"`
	Have2FA      *bool         `json:"have2FA,omitempty"`
	Type         string        `json:"type,omitempty"`
	Created      *int64        `json:"totpCreationDateTime,omitempty"`
	Result       *FactorResult `json:"result,omitempty"`
}
type FactorResult struct {
	OTPAuth    string   `json:"otpAuth,omitempty"`
	Backup     []string `json:"backupCode,omitempty"`
	Recovery   string   `json:"recoveryCode,omitempty"`
	Email      string   `json:"email,omitempty"`
	EmailLower string   `json:"emailLowerCase,omitempty"`
}
type SendCodeResponse struct {
	Success     bool   `json:"success"`
	Message     string `json:"message"`
	Other       *bool  `json:"isUsingOtherVerificationMethodOtherThanEmail,omitempty"`
	Cooling     bool   `json:"isCoolingDown"`
	MaxSends    bool   `json:"isMaxDailyCreateAttempts"`
	MaxAttempts bool   `json:"isMaxDailyVerifierAttempts"`
}

func factorReply(ctx context.Context, d action.Factor, totp, create bool) FactorResponse {
	label, remove := "Email", "用户删除 Email 2FA"
	if totp {
		label, remove = "TOTP", "已登录用户通过密码和 TOTP 验证码删除身份验证器"
	}
	r := FactorResponse{Success: d.Applied(), ExistingType: d.ExistingType}
	if create {
		r.IsExists = new(d.ExistingType != "")
	}
	if d.Data != nil {
		data := FactorResult(*d.Data)
		r.Result = &data
	}
	switch d.Code {
	case action.CreateSession:
		r.Message = "创建 " + label + " 身份验证器失败，非法用户"
	case action.CreateOriginDenied:
		r.Message = "创建 " + label + " 身份验证器失败，非法用户"
	case action.AlreadyEnabled:
		r.Message = "创建 " + label + " 身份验证器失败，已开启 " + strings.ToUpper(d.ExistingType) + " 2FA"
	case action.DeviceLookupFailed:
		r.Message = "创建 TOTP 身份验证器失败，验证器唯一检查失败"
	case action.StoredDeviceEnabled:
		r.Message = "创建 TOTP 身份验证器失败，数据库中已经存储了一个启用的身份验证器"
	case action.KeyGenerationFailed:
		r.Message = "创建 TOTP 身份验证器失败"
	case action.PendingWriteFailed:
		r.Message = "创建 TOTP 身份验证器失败，保存数据失败"
	case action.EmailMissing:
		r.Message = "创建 Email 2FA 身份验证器失败，未找到邮箱"
	case action.EmailWriteFailed:
		r.Message = "创建 Email 2FA 身份验证器失败，保存数据失败"
	case action.Created:
		r.Message = "创建 " + label + " 身份验证器成功"
	case action.ConfirmSession:
		r.Message = "确认绑定 TOTP 设备失败，非法用户"
	case action.ConfirmOriginDenied:
		r.Message = "确认绑定 TOTP 设备失败，非法用户"
	case action.ConfirmInvalid:
		r.Message = "确认绑定 TOTP 设备失败，验证失败"
	case action.ConfirmProofFailed:
		r.Message = "确认绑定 TOTP 设备失败，验证失败"
	case action.RecoveryGenerationFailed:
		r.Message = "确认绑定 TOTP 设备失败，验证失败"
	case action.ConfirmWriteFailed:
		r.Message = "确认绑定 TOTP 设备失败，更新失败"
	case action.Confirmed:
		r.Message = "已绑定 TOTP 设备"
	case action.DisableInvalid:
		r.Message = remove + "失败，参数不合法"
	case action.DisableOriginDenied:
		r.Message = remove + "失败，参数不合法"
	case action.DisableSession:
		r.Message = remove + "失败，用户校验未通过"
	case action.FactorMismatch:
		r.Message = remove + "失败，当前身份验证方式不匹配"
	case action.PasswordMismatch:
		r.Message = remove + "失败，密码错误"
	case action.DisableProofFailed:
		r.Message = remove + "失败，验证失败或验证码错误"
	case action.DisableTOTPWriteFailed:
		r.Message = remove + "失败，删除失败"
	case action.DisableEmailWriteFailed:
		r.Message = remove + "失败，关闭失败"
	case action.TOTPDisabled:
		r.Message = "删除 TOTP 身份验证器成功"
	case action.EmailDisabled:
		r.Message = "用户删除 Email 2FA 成功"
	}
	Report(ctx, r.Success, transport.FailureKind(d.Disposition))
	return r
}
func mailReply(ctx context.Context, d action.Delivery, bound bool) SendCodeResponse {
	prefix := "发送通用邮箱验证码"
	r := SendCodeResponse{Success: d.Applied(), Cooling: d.Cooling, MaxSends: d.MaxSends, MaxAttempts: d.MaxAttempts}
	if bound {
		prefix = "发送通用 2FA 邮箱验证码"
		r.Other = new(d.Code == action.OtherFactor)
	}
	switch d.Code {
	case action.InvalidSend:
		r.Message = prefix + "失败，参数不合法"
	case action.SendOriginDenied:
		r.Message = prefix + "失败，参数不合法"
	case action.MailSessionFailed:
		r.Message = prefix + "失败，用户校验未通过"
	case action.OtherFactor:
		r.Message = prefix + "失败，用户使用的非邮箱 2FA"
	case action.MailAccountIncomplete:
		r.Message = prefix + "失败，用户邮箱或 2FA 类型不存在"
	case action.SendBusy:
		r.Message = prefix + "失败，操作过于频繁，请稍后再试"
	case action.CodeGenerationFailed:
		r.Message = prefix + "失败"
	case action.TemplateFailed:
		r.Message = prefix + "失败，获取邮件模板失败"
	case action.MailerMissing:
		r.Message = prefix + "失败，邮件发送失败"
	case action.ReservationFailed:
		r.Message = prefix + "失败，存储验证码失败"
	case action.AttemptsExceeded:
		r.Message = prefix + "失败，已达今日验证上限，请明日再试"
	case action.SendsExceeded:
		r.Message = prefix + "失败，已达今日创建上限，请明日再试"
	case action.Cooldown:
		r.Message = prefix + "失败，操作过于频繁，请稍后再试"
	case action.InvalidReservation:
		r.Message = prefix + "失败，存储验证码失败"
	case action.DeliveryFailed:
		r.Message = prefix + "失败，邮件发送失败"
	case action.RestoreFailed:
		r.Message = prefix + "失败，邮件发送和状态恢复失败"
	case action.Sent:
		r.Message = prefix + "成功"
	}
	Report(ctx, r.Success, transport.FailureKind(d.Disposition))
	return r
}
