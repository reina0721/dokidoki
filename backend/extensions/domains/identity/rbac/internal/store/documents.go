package store

type RBACPath struct {
	ID             any     `bson:"_id,omitempty" json:"_id,omitempty"`
	Version        *int    `bson:"__v,omitempty" json:"__v,omitempty"`
	UUID           string  `bson:"apiPathUuid" json:"apiPathUuid"`
	Path           string  `bson:"apiPath" json:"apiPath"`
	Type           *string `bson:"apiPathType,omitempty" json:"apiPathType,omitempty"`
	Color          *string `bson:"apiPathColor,omitempty" json:"apiPathColor,omitempty"`
	Description    *string `bson:"apiPathDescription,omitempty" json:"apiPathDescription,omitempty"`
	Creator        string  `bson:"creatorUuid" json:"creatorUuid"`
	Editor         string  `bson:"lastEditorUuid" json:"lastEditorUuid"`
	Created        int64   `bson:"createDateTime" json:"createDateTime"`
	Edited         int64   `bson:"editDateTime" json:"editDateTime"`
	IsAssignedOnce *bool   `bson:"isAssignedOnce,omitempty" json:"isAssignedOnce,omitempty"`
}

type RBACRole struct {
	ID          any         `bson:"_id,omitempty" json:"_id,omitempty"`
	Version     *int        `bson:"__v,omitempty" json:"__v,omitempty"`
	UUID        string      `bson:"roleUuid" json:"roleUuid"`
	Name        string      `bson:"roleName" json:"roleName"`
	Type        *string     `bson:"roleType,omitempty" json:"roleType,omitempty"`
	Color       *string     `bson:"roleColor,omitempty" json:"roleColor,omitempty"`
	Description *string     `bson:"roleDescription,omitempty" json:"roleDescription,omitempty"`
	Permissions []string    `bson:"apiPathPermissions" json:"apiPathPermissions"`
	Creator     string      `bson:"creatorUuid" json:"creatorUuid"`
	Editor      string      `bson:"lastEditorUuid" json:"lastEditorUuid"`
	Created     int64       `bson:"createDateTime" json:"createDateTime"`
	Edited      int64       `bson:"editDateTime" json:"editDateTime"`
	Paths       *[]RBACPath `bson:"apiPathList,omitempty" json:"apiPathList,omitempty"`
}

type RBACUserRoles struct {
	ID       any        `bson:"_id,omitempty" json:"_id,omitempty"`
	UID      int64      `bson:"uid" json:"uid"`
	UUID     string     `bson:"uuid" json:"uuid"`
	Username *string    `bson:"username" json:"username,omitempty"`
	Nickname *string    `bson:"userNickname" json:"userNickname,omitempty"`
	Avatar   *string    `bson:"avatar" json:"avatar,omitempty"`
	Roles    []RBACRole `bson:"roles" json:"roles"`
}

// Search describes the filters and paging passed to the two RBAC collection queries.
type RBACSearch struct {
	Page, PageSize int64
	Path           struct {
		Path                     string
		Type, Color, Description *string
	}
	Role struct {
		Name                     string
		Type, Color, Description *string
	}
}
