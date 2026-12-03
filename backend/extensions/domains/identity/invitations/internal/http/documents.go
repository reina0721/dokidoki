package http

import (
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
)

type invitation struct {
	Version      int    `json:"-"`
	CreatorUUID  string `json:"creatorUUID"`
	CreatorUID   int64  `json:"creatorUid"`
	Code         string `json:"invitationCode"`
	Generated    int64  `json:"generationDateTime"`
	Pending      bool   `json:"isPending"`
	Disabled     bool   `json:"disabled"`
	Assignee     *int64 `json:"assignee,omitempty"`
	AssigneeUUID string `json:"assigneeUUID,omitempty"`
	Used         *int64 `json:"usedDateTime,omitempty"`
	Created      int64  `json:"createDateTime"`
	Edited       int64  `json:"editDateTime"`
}

type invitationListItem struct {
	ID         json.RawMessage `json:"_id,omitempty"`
	CreatorUID int64           `json:"creatorUid"`
	Code       string          `json:"invitationCode"`
	Generated  int64           `json:"generationDateTime"`
	Pending    bool            `json:"isPending"`
	Assignee   *int64          `json:"assignee,omitempty"`
	Used       *int64          `json:"usedDateTime,omitempty"`
}

func projectListItem(row api.InvitationListItem) invitationListItem {
	return invitationListItem{ID: json.RawMessage(row.ID), CreatorUID: row.CreatorUID, Code: row.Code, Generated: row.Generated, Pending: row.Pending, Assignee: row.Assignee, Used: row.Used}
}

func projectRows[T, U any](rows []T, project func(T) U) []U {
	if rows == nil {
		return nil
	}
	out := make([]U, len(rows))
	for i, row := range rows {
		out[i] = project(row)
	}
	return out
}
