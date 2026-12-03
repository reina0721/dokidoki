package http

import "github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/store"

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
	ID         any    `json:"_id,omitempty"`
	CreatorUID int64  `json:"creatorUid"`
	Code       string `json:"invitationCode"`
	Generated  int64  `json:"generationDateTime"`
	Pending    bool   `json:"isPending"`
	Assignee   *int64 `json:"assignee,omitempty"`
	Used       *int64 `json:"usedDateTime,omitempty"`
}

func projectListItem(row store.InvitationListItem) invitationListItem { return invitationListItem(row) }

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
