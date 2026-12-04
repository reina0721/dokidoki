package store

type RBACPath struct {
	ID             any     `bson:"_id,omitempty"`
	Version        *int    `bson:"__v,omitempty"`
	UUID           string  `bson:"apiPathUuid"`
	Path           string  `bson:"apiPath"`
	Type           *string `bson:"apiPathType,omitempty"`
	Color          *string `bson:"apiPathColor,omitempty"`
	Description    *string `bson:"apiPathDescription,omitempty"`
	Creator        string  `bson:"creatorUuid"`
	Editor         string  `bson:"lastEditorUuid"`
	Created        int64   `bson:"createDateTime"`
	Edited         int64   `bson:"editDateTime"`
	IsAssignedOnce *bool   `bson:"isAssignedOnce,omitempty"`
}

type RBACRole struct {
	ID          any         `bson:"_id,omitempty"`
	Version     *int        `bson:"__v,omitempty"`
	UUID        string      `bson:"roleUuid"`
	Name        string      `bson:"roleName"`
	Type        *string     `bson:"roleType,omitempty"`
	Color       *string     `bson:"roleColor,omitempty"`
	Description *string     `bson:"roleDescription,omitempty"`
	Permissions []string    `bson:"apiPathPermissions"`
	Creator     string      `bson:"creatorUuid"`
	Editor      string      `bson:"lastEditorUuid"`
	Created     int64       `bson:"createDateTime"`
	Edited      int64       `bson:"editDateTime"`
	Paths       *[]RBACPath `bson:"apiPathList,omitempty"`
}

type RBACUserRoles struct {
	ID       any        `bson:"_id,omitempty"`
	UID      int64      `bson:"uid"`
	UUID     string     `bson:"uuid"`
	Username *string    `bson:"username"`
	Nickname *string    `bson:"userNickname"`
	Avatar   *string    `bson:"avatar"`
	Roles    []RBACRole `bson:"roles"`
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
