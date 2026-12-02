package paths

import "testing"

func TestMissingIdentityDoesNotWrite(t *testing.T) {
	r := CreatePath(nil, t.Context(), "actor", Input{}, nil, nil)
	if r.Success || r.Message != "创建 RBAC API 路径时出错，未知错误" {
		t.Fatal(r)
	}
}
