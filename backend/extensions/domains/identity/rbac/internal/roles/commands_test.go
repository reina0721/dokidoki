package roles

import "testing"

func TestMissingIdentityDoesNotWrite(t *testing.T) {
	r := CreateRole(nil, t.Context(), "actor", Input{}, nil, nil)
	if r.Success || r.Message != "创建 RBAC 角色时出错，未知错误" {
		t.Fatal(r)
	}
}
