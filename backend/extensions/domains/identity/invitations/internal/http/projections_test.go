package http

import (
	"encoding/json"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/issue"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/query"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/store"
)

func TestInvitationStorageProjectionBytes(t *testing.T) {
	issued := issue.Result{State: issue.Issued, Invitation: store.Invitation{Version: 5, CreatorUUID: "owner", CreatorUID: 7, Code: "new", Generated: 11, Created: 12, Edited: 13}}
	entry := store.InvitationListItem{ID: "row", CreatorUID: 7, Code: "claimed", Generated: 11, Assignee: new(int64(0)), Used: new(int64(0))}
	for _, tc := range []struct {
		name  string
		reply Reply
		want  string
	}{
		{"new code", issueReply(t.Context(), issued), `{"success":true,"message":"生成邀请码成功","isCoolingDown":false,"invitationCodeResult":{"creatorUUID":"owner","creatorUid":7,"invitationCode":"new","generationDateTime":11,"isPending":false,"disabled":false,"createDateTime":12,"editDateTime":13}}`},
		{"claimed code", listReply(query.List{State: query.Listed, Rows: []store.InvitationListItem{entry}}), `{"success":true,"message":"已成功获取邀请码列表","invitationCodeResult":[{"_id":"row","creatorUid":7,"invitationCode":"claimed","generationDateTime":11,"isPending":false,"assignee":0,"usedDateTime":0}]}`},
		{"zero rows", listReply(query.List{State: query.Listed, Rows: []store.InvitationListItem{}}), `{"success":true,"message":"已成功获取邀请码列表","invitationCodeResult":[]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, err := json.Marshal(tc.reply)
			if err != nil || string(body) != tc.want {
				t.Fatalf("entity %s, error %v", body, err)
			}
		})
	}
}
