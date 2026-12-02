package query

import "testing"

func TestMalformedCodeCannotReachMongoOrRevealUser(t *testing.T) {
	s := Accounts{}
	for _, code := range []string{"", "KIRA-lower-A001", "KIRA-A001-B002 "} {
		checked := s.CheckInvitation(t.Context(), code)
		if checked.Success || checked.Available == nil || *checked.Available || checked.Message != "检查邀请码可用性失败，参数不合法" {
			t.Fatal(checked)
		}
		found := s.InvitationUser(t.Context(), code)
		if found.Success || found.User != (struct{}{}) || found.Message != "管理员以邀请码查询用户失败，邀请码不可用" {
			t.Fatal(found)
		}
	}
}
