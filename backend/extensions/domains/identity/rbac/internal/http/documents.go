package endpoint

import (
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
)

type apiPath struct {
	ID             json.RawMessage `json:"_id,omitempty"`
	Version        *int            `json:"__v,omitempty"`
	UUID           string          `json:"apiPathUuid"`
	Path           string          `json:"apiPath"`
	Type           *string         `json:"apiPathType,omitempty"`
	Color          *string         `json:"apiPathColor,omitempty"`
	Description    *string         `json:"apiPathDescription,omitempty"`
	Creator        string          `json:"creatorUuid"`
	Editor         string          `json:"lastEditorUuid"`
	Created        int64           `json:"createDateTime"`
	Edited         int64           `json:"editDateTime"`
	IsAssignedOnce *bool           `json:"isAssignedOnce,omitempty"`
}

type roleRecord struct {
	ID          json.RawMessage `json:"_id,omitempty"`
	Version     *int            `json:"__v,omitempty"`
	UUID        string          `json:"roleUuid"`
	Name        string          `json:"roleName"`
	Type        *string         `json:"roleType,omitempty"`
	Color       *string         `json:"roleColor,omitempty"`
	Description *string         `json:"roleDescription,omitempty"`
	Permissions []string        `json:"apiPathPermissions"`
	Creator     string          `json:"creatorUuid"`
	Editor      string          `json:"lastEditorUuid"`
	Created     int64           `json:"createDateTime"`
	Edited      int64           `json:"editDateTime"`
	Paths       *[]apiPath      `json:"apiPathList,omitempty"`
}

type userRoles struct {
	ID       json.RawMessage `json:"_id,omitempty"`
	UID      int64           `json:"uid"`
	UUID     string          `json:"uuid"`
	Username *string         `json:"username,omitempty"`
	Nickname *string         `json:"userNickname,omitempty"`
	Avatar   *string         `json:"avatar,omitempty"`
	Roles    []roleRecord    `json:"roles"`
}

func projectPath(p api.RBACPath) apiPath { return apiPath(p) }
func projectRole(r api.RBACRole) roleRecord {
	out := roleRecord{ID: r.ID, Version: r.Version, UUID: r.UUID, Name: r.Name, Type: r.Type, Color: r.Color, Description: r.Description, Permissions: r.Permissions, Creator: r.Creator, Editor: r.Editor, Created: r.Created, Edited: r.Edited}
	if r.Paths != nil {
		paths := projectRows(*r.Paths, projectPath)
		out.Paths = &paths
	}
	return out
}
func projectUser(r api.RBACUserRoles) userRoles {
	return userRoles{ID: r.ID, UID: r.UID, UUID: r.UUID, Username: r.Username, Nickname: r.Nickname, Avatar: r.Avatar, Roles: projectRows(r.Roles, projectRole)}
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
