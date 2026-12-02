package http

import (
	"encoding/json"
	"testing"
)

func TestInvitationRepliesDistinguishEmptyUserListAndFalse(t *testing.T) {
	f := false
	for _, tc := range []struct {
		reply Reply
		want  string
	}{
		{Reply{User: struct{}{}, Message: "no"}, `{"success":false,"message":"no","userInfoResult":{}}`},
		{Reply{Invitation: []any{}, Message: "no"}, `{"success":false,"message":"no","invitationCodeResult":[]}`},
		{Reply{Available: &f}, `{"success":false,"message":"","isAvailableInvitationCode":false}`},
	} {
		raw, err := json.Marshal(tc.reply)
		if err != nil || string(raw) != tc.want {
			t.Fatal(string(raw), err)
		}
	}
}
