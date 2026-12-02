package endpoint

type Colors interface{ ValidHexColor(string) bool }

func (r Handler) validColor(s *string) bool {
	return s == nil || *s == "" || len(*s) == 9 && r.Colors.ValidHexColor(*s)
}

func uniqueRBACNames(names []string) ([]string, bool) {
	seen := make(map[string]bool, len(names))
	out := make([]string, 0, len(names))
	for _, name := range names {
		if name == "" {
			return nil, false
		}
		if !seen[name] {
			out = append(out, name)
			seen[name] = true
		}
	}
	return out, true
}

func (r Handler) PrepareRBACCreatePath(in *pathInput) *Response {
	if in == nil || (in.Path != "" && !r.validColor(in.Color)) {
		return &Response{Message: "创建 RBAC API 路径失败，参数不合法"}
	}
	return nil
}

func (r Handler) PrepareRBACCreateRole(in *roleInput) *Response {
	if in == nil || (in.Name != "" && !r.validColor(in.Color)) {
		return &Response{Message: "创建 RBAC 角色失败，参数不合法"}
	}
	return nil
}

func PrepareRBACDeletePath(in *pathInput) *Response {
	if in == nil || in.Path == "" {
		assigned := false
		return &Response{Message: "删除 RBAC API 路径失败，参数不合法", IsAssigned: &assigned}
	}
	return nil
}

func PrepareRBACDeleteRole(in *roleInput) *Response {
	if in == nil || in.Name == "" {
		return &Response{Message: "删除 RBAC 角色失败，参数不合法"}
	}
	return nil
}

func PrepareRBACPermissions(in *roleInput) *Response {
	if in != nil && in.Name != "" {
		if paths, ok := uniqueRBACNames(in.Permissions); ok {
			in.Permissions = paths
			return nil
		}
	}
	return &Response{Message: "为角色更新 API 路径权限失败，参数不合法"}
}

func PrepareRBACUserRoles(in *userInput) *Response {
	if in != nil && (in.UUID != "" || in.UID != nil) {
		if roles, ok := uniqueRBACNames(in.Roles); ok {
			in.Roles = roles
			return nil
		}
	}
	return &Response{Message: "管理员更新用户角色失败，参数不合法"}
}
