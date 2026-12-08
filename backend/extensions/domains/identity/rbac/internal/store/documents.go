package store

type permissionDoc struct {
	PermissionID string `store:"apiPathUuid"`
	Code         string `store:"apiPath"`
	Category     string `store:"apiPathType,omitempty"`
	Color        string `store:"apiPathColor,omitempty"`
	Description  string `store:"apiPathDescription,omitempty"`
	Creator      string `store:"creatorUuid"`
	Editor       string `store:"lastEditorUuid"`
	Created      int64  `store:"createDateTime"`
	Edited       int64  `store:"editDateTime"`
	Assigned     bool   `store:"isAssignedOnce,omitempty"`
}

type roleDoc struct {
	RoleID      string   `store:"roleUuid"`
	Name        string   `store:"roleName"`
	Category    string   `store:"roleType,omitempty"`
	Color       string   `store:"roleColor,omitempty"`
	Description string   `store:"roleDescription,omitempty"`
	Permissions []string `store:"apiPathPermissions"`
	Creator     string   `store:"creatorUuid"`
	Editor      string   `store:"lastEditorUuid"`
	Created     int64    `store:"createDateTime"`
	Edited      int64    `store:"editDateTime"`
}
