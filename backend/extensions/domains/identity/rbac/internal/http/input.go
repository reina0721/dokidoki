package endpoint

import (
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
)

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

func (v pathInput) object() audit.Reference { return audit.Ref("rbac-path", v.Path) }
func (v roleInput) object() audit.Reference { return audit.Ref("rbac-role", v.Name) }
func (v userInput) object() audit.Reference {
	if v.UUID != "" {
		return audit.Ref("account", v.UUID)
	}
	if v.UID != nil {
		return audit.Ref("account-uid", strconv.FormatInt(*v.UID, 10))
	}
	return audit.Reference{}
}
