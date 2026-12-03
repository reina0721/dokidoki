package endpoint

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/result"
)

type Response struct {
	Disposition audit.Outcome `json:"-"`
	Success     bool          `json:"success"`
	Message     string        `json:"message"`
	Result      any           `json:"result,omitempty"`
	Count       *int64        `json:"count,omitempty"`
	IsAssigned  *bool         `json:"isAssigned,omitempty"`
}

func decisionReply(d result.Decision) Response {
	r := Response{Disposition: d.Disposition}
	switch d.Code {
	case result.RoleNameMissing:
		r.Message = "创建 RBAC 角色时出错，未知错误"
	case result.RoleWriteFailed, result.RoleIDUnavailable:
		r.Message = "创建 RBAC 角色失败，数据插入失败"
	case result.RoleCreated:
		r.Message = "创建 RBAC 角色成功"
		r.Success = true
		r.Result = projectRole(*d.Role)
	case result.RoleDeleteFailed:
		r.Message = "删除 RBAC 角色失败，数据插入失败"
	case result.RoleDeleted:
		r.Message = "删除 RBAC 角色成功"
		r.Success = true
	case result.PermissionPathUnknown:
		r.Message = "为角色更新 API 路径权限失败，检查 API 路径未通过，可能是因为将一个不存在的路径添加到角色中"
	case result.PermissionWriteFailed:
		r.Message = "为角色更新 API 路径权限失败，更新失败"
	case result.PermissionsUpdated:
		r.Message = "为角色更新 API 路径权限成功"
		r.Success = true
		r.Result = projectRole(*d.Role)
	case result.PathMissing:
		r.Message = "创建 RBAC API 路径时出错，未知错误"
	case result.PathWriteFailed, result.PathIDUnavailable:
		r.Message = "创建 RBAC API 路径失败，数据插入失败"
	case result.PathCreated:
		r.Message = "创建 RBAC API 路径成功"
		r.Success = true
		r.Result = projectPath(*d.Path)
	case result.PathAssigned:
		r.Message = "删除 RBAC API 路径失败，该 API 路径已经被绑定到一个角色，请先将其从角色中移出才能删除。"
		r.IsAssigned = new(true)
	case result.PathDeleteFailed:
		r.Message = "删除 RBAC API 路径失败，数据删除失败"
		r.IsAssigned = new(false)
	case result.PathDeleted:
		r.Message = "删除 RBAC API 路径成功"
		r.Success = true
		r.IsAssigned = new(false)
	case result.SubjectMissing:
		r.Message = "管理员更新用户角色失败，未找到用户 UUID"
	case result.GrantRoleUnknown:
		r.Message = "管理员更新用户角色失败，检查角色未通过，可能是因为将一个不存在的角色绑定给用户"
	case result.GrantWriteFailed:
		r.Message = "管理员更新用户角色失败，更新失败"
	case result.GrantsUpdated:
		r.Message = "管理员更新用户角色成功"
		r.Success = true
	case result.UserLookupFailed, result.InvalidLookupUID:
		r.Message = "通过 UID 获取一个用户的角色失败，查询数据失败"
	case result.UserRead:
		r.Message = "通过 UID 获取一个用户的角色成功"
		r.Success = true
		r.Result = projectUser(*d.User)
	}
	return r
}
