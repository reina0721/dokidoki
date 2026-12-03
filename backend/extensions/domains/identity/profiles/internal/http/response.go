package httpapi

import (
	"fmt"
	"math"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
)

type JSON interface {
	Read(http.ResponseWriter, *http.Request, any) bool
	Write(http.ResponseWriter, any)
	Encode(http.ResponseWriter, any)
}
type Cookies interface {
	Read(*http.Request) struct{ UID, UUID, Token, Email, BootstrapHint string }
	Refresh(http.ResponseWriter, string, string)
	Clear(http.ResponseWriter)
	DecimalPrefix(string) (int64, bool)
}
type Decisions interface {
	Protect(bool, func(http.ResponseWriter), func(http.ResponseWriter, *http.Request, identity.Subject) (func(), bool)) http.HandlerFunc
}

func (h Handlers) rejectReply(reply response) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) { h.JSON.Encode(w, reply) }
}
func (h Handlers) rejectSession(message string) func(http.ResponseWriter) {
	return h.rejectReply(response{Message: message})
}
func (h Handlers) body(w http.ResponseWriter, r *http.Request) (profile.Fields, bool) {
	var body profile.Fields
	ok := h.JSON.Read(w, r, &body)
	return body, ok
}

func profileFallback(cookie string, body profile.Fields, key string) string {
	if cookie != "" {
		return cookie
	}
	s, _ := body[key].(string)
	return s
}

func profileNumber(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		if math.Trunc(n) == n && math.Abs(n) <= float64((1<<53-1)) {
			return int64(n), true
		}
	case int32:
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	}
	return 0, false
}

type profileRequest struct {
	disposition audit.Outcome
	fields      profile.Fields
	target      string
	uid         int64
}

type response struct {
	Disposition         audit.Outcome  `json:"-"`
	Success             bool           `json:"success"`
	Message             string         `json:"message"`
	Result              any            `json:"result,omitempty"`
	UserSettings        profile.Fields `json:"userSettings,omitempty"`
	TotalCount          *int64         `json:"totalCount,omitempty"`
	Exists              *bool          `json:"exists,omitempty"`
	IsAvailableUsername *bool          `json:"isAvailableUsername,omitempty"`
	IsBlocked           *bool          `json:"isBlocked,omitempty"`
	IsBlockedByOther    *bool          `json:"isBlockedByOther,omitempty"`
	IsHidden            *bool          `json:"isHidden,omitempty"`
}

func (h Handlers) write(w http.ResponseWriter, reply profile.Outcome) {
	h.JSON.Write(w, legacyProfile(reply))
}

func legacyProfile(r profile.Outcome) response {
	out := response{Disposition: r.Disposition}
	if r.Visibility != nil {
		out.IsBlocked, out.IsBlockedByOther, out.IsHidden = &r.Visibility.Blocked, &r.Visibility.ByOther, &r.Visibility.Hidden
	}
	prefix := "管理员获取用户信息"
	if r.BlockedOnly {
		prefix = "获取所有被封禁用户的信息"
	}
	switch r.Code {
	case profile.SelfCredentialsMissing:
		out.Message = "通过 UUID 获取用户信息失败，uuid 或 token 为空"
	case profile.SelfSessionDenied:
		out.Message = "通过 UUID 获取用户信息时失败，用户的 token 校验未通过，非法用户！"
	case profile.SelfReadFailed:
		out.Message = "通过 UID 获取用户信息时失败，查询数据时出错"
	case profile.SelfRead:
		out.Message = "获取用户信息成功"
		out.Success = true
		out.Result = r.Document
	case profile.BootstrapHintMissing:
		out.Message = "根据 uid 和标识获取用户初始化数据失败，uid 或 userDataBootstrapHint 为空"
	case profile.BootstrapHintDenied:
		out.Message = "根据 uid 和标识获取用户初始化数据失败，用户的 userDataBootstrapHint 校验未通过，非法用户！"
	case profile.BootstrapReadFailed:
		out.Message = "通过 UID 获取用户信息时失败，查询数据时出错"
	case profile.BootstrapRead:
		out.Message = "获取用户信息成功"
		out.Success = true
		out.Result = r.Document
	case profile.PublicReadFailed:
		out.Message = "获取用户信息时失败，结果异常"
	case profile.MutuallyBlocked:
		out.Message = "获取用户信息时失败，你与该用户已双向屏蔽"
		out.Success = true
	case profile.ViewerBlockedSubject:
		out.Message = "获取用户信息时失败，你已屏蔽该用户"
		out.Success = true
	case profile.PublicRead:
		out.Message = "获取用户信息成功"
		out.Success = true
		out.Result = r.Document
	case profile.InvalidUID:
		out.Message = "获取用户是否存在时失败，请求参数不合法"
		out.Exists = new(false)
	case profile.ExistsFailed:
		out.Message = "获取用户是否存在时失败，查询失败"
		out.Exists = new(false)
	case profile.ProfileExists:
		out.Message = "用户存在"
		out.Success = true
		out.Exists = new(true)
	case profile.ProfileMissing:
		out.Message = "用户不存在"
		out.Success = true
		out.Exists = new(false)
	case profile.InvalidNameLength:
		out.Message = "检查用户名失败，参数不合法"
		out.IsAvailableUsername = new(false)
	case profile.InvalidName:
		out.Message = "用户名不合法"
		out.IsAvailableUsername = new(true)
	case profile.NameLookupFailed:
		out.Message = "检查用户名时出错，请求用户数据出错"
		out.IsAvailableUsername = new(false)
	case profile.NameAvailable:
		out.Message = "用户名可用"
		out.Success = true
		out.IsAvailableUsername = new(true)
	case profile.NameTaken:
		out.Message = "用户名重复"
		out.Success = true
		out.IsAvailableUsername = new(false)
	case profile.InvalidPatch:
		out.Message = "更新用户数据时失败，未知异常"
	case profile.UpdateNameUnavailable, profile.UpdateNameLookupFailed:
		out.Message = "更新用户信息失败，用户重名"
	case profile.InvalidNickname:
		out.Message = "更新用户信息失败，用户昵称不合法"
	case profile.SignatureTooLong:
		out.Message = "更新用户信息失败，用户签名过长，最大长度为 200 个字符"
	case profile.UpdateSessionDenied:
		out.Message = "更新用户数据时失败，非法用户！"
	case profile.UpdateFailed:
		out.Message = "更新用户信息失败，没有返回用户数据"
	case profile.ProfileUpdated:
		out.Message = "更新用户信息成功"
		out.Success = true
		out.Result = r.Document
	case profile.MissingSettingsSession:
		out.Message = "获取用户个性设置失败，用户验证时未通过"
	case profile.SettingsSessionDenied:
		out.Message = "获取用户个性设置失败，用户验证时未通过"
	case profile.SettingsReadFailed:
		out.Message = "获取用户个性设置失败，查询未成功"
	case profile.SettingsRead:
		out.Message = "获取用户设置成功！"
		out.Success = true
		out.UserSettings = r.Document
	case profile.MissingSettingsWriter:
		out.Message = "更新或创建用户设置失败，非法用户！"
	case profile.SettingsWriterDenied:
		out.Message = "更新或创建用户设置失败，非法用户！"
	case profile.InvalidSettings:
		out.Message = "更新或创建用户设置失败，必要的数据为空或关联平台信息出错"
	case profile.SettingsOriginDenied:
		out.Message = "更新或创建用户设置失败，非法用户！"
	case profile.SettingsWriteFailed:
		out.Message = "更新或创建用户设置失败，没有返回用户设置数据"
	case profile.SettingsUpdated:
		out.Message = "更新或创建用户设置成功"
		out.Success = true
		out.UserSettings = r.Document
	case profile.InvalidSort:
		out.Message = prefix + "失败，排序参数不合法"
		out.TotalCount = &r.Count
	case profile.InvalidPage:
		out.Message = prefix + "失败，请求参数不合法"
		out.TotalCount = &r.Count
	case profile.ReviewReadFailed:
		out.Message = prefix + "失败，查询数据失败"
		out.TotalCount = &r.Count
	case profile.ReviewsRead:
		out.Message = prefix + "成功"
		out.Success = true
		out.TotalCount = &r.Count
		out.Result = r.Rows
	case profile.ApprovalFailed:
		out.Message = "管理员通过用户信息审核失败，向数据库更新数据失败"
	case profile.Approved:
		out.Message = "管理员通过用户信息审核成功"
		out.Success = true
	case profile.ClearSubjectMissing:
		out.Message = "管理员清空某个用户的信息失败，UUID 不存在"
	case profile.ClearNameGenerationFailed:
		out.Message = "管理员清空某个用户的信息失败，向数据库更新数据失败"
	case profile.ClearWriteFailed:
		out.Message = "管理员清空某个用户的信息失败，向数据库更新数据失败"
	case profile.Cleared:
		out.Message = "管理员清空某个用户的信息成功"
		out.Success = true
	case profile.InvalidEditName:
		out.Message = "管理员编辑用户信息时出错，未知错误"
	case profile.EditNameCheckFailed:
		out.Message = "管理员编辑用户信息失败，用户名不可用"
	case profile.EditNameUnavailable:
		out.Message = "管理员编辑用户信息失败，用户名不可用"
	case profile.EditSubjectMissing:
		out.Message = "管理员编辑用户信息失败，UUID 不存在"
	case profile.EditFailed:
		out.Message = "管理员编辑用户信息失败，向数据库更新数据失败"
	case profile.Edited:
		out.Message = "管理员编辑用户信息成功"
		out.Success = true
	case profile.RotationFailed:
		out.Message = "管理员重置所有用户的 userDataBootstrapHint 时出错，未知错误"
	case profile.Rotated:
		out.Message = fmt.Sprintf("userDataBootstrapHint 轮换完成，一共轮换了 %d 条用户数据", r.Count)
		out.Success = true
	}
	return out
}
