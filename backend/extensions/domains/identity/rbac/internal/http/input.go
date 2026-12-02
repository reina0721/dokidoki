package endpoint

type pathInput struct {
	Path        string  `json:"apiPath" in:"form=apiPath"`
	Type        *string `json:"apiPathType" in:"form=apiPathType"`
	Color       *string `json:"apiPathColor" in:"form=apiPathColor"`
	Description *string `json:"apiPathDescription" in:"form=apiPathDescription"`
}

type roleInput struct {
	Name        string   `json:"roleName" in:"form=roleName"`
	Type        *string  `json:"roleType" in:"form=roleType"`
	Color       *string  `json:"roleColor" in:"form=roleColor"`
	Description *string  `json:"roleDescription" in:"form=roleDescription"`
	Permissions []string `json:"apiPathPermissions"`
}

type userInput struct {
	UUID  string   `json:"uuid"`
	UID   *int64   `json:"uid"`
	Roles []string `json:"newRoles"`
}
