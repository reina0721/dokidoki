package grants

import "testing"

func TestMissingIdentityDoesNotWrite(t *testing.T) {
	r := SetUserRoles(nil, t.Context(), "actor", Input{})
	if r.Success || r.Message != "管理员更新用户角色失败，未找到用户 UUID" {
		t.Fatal(r)
	}
}
