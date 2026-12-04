package sqlite

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
)

const pathColumns = "p.wire_id,p.version,p.uuid,p.path,p.type,p.color,p.description,p.creator,p.editor,p.created_ms,p.edited_ms"

// Permissions retain assignment order, including an explicit empty array.
// The role detail and list projections both use these columns.
const roleColumns = `r.wire_id,r.version,r.uuid,r.name,r.type,r.color,r.description,r.creator,r.editor,r.created_ms,r.edited_ms,
 CASE WHEN r.permissions_present THEN (SELECT json_group_array(path ORDER BY ordinal) FROM rbac_role_paths WHERE role_id=r.row_id) ELSE 'null' END`

type scanner interface{ Scan(...any) error }

func pathFields(p *api.RBACPath, wire *string) []any {
	return []any{wire, &p.Version, &p.UUID, &p.Path, &p.Type, &p.Color, &p.Description, &p.Creator, &p.Editor, &p.Created, &p.Edited}
}
func readRole(row scanner) (api.RBACRole, error) {
	var p api.RBACRole
	var wire, permissions string
	err := row.Scan(&wire, &p.Version, &p.UUID, &p.Name, &p.Type, &p.Color, &p.Description, &p.Creator, &p.Editor, &p.Created, &p.Edited, &permissions)
	if err != nil {
		return p, err
	}
	p.ID = json.RawMessage(wire)
	err = json.Unmarshal([]byte(permissions), &p.Permissions)
	return p, err
}
func (s Store) LookupPath(ctx context.Context, a api.Subject, path string) (bool, error) {
	var field string
	var key any
	switch {
	case a.UID != nil && a.UUID == "" && *a.UID >= 0 && *a.UID <= 1<<53-1:
		field = "uid"
		key = *a.UID
	case a.UUID != "" && a.UID == nil:
		field = "uuid"
		key = a.UUID
	default:
		return false, nil
	}
	r, err := s.Database.Runner(ctx)
	if err != nil {
		return false, err
	}
	var allowed bool
	err = r.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM `+identifier(s.Accounts.RoleMembershipSourceV1())+` a
 JOIN json_each(a.roles_json) membership JOIN rbac_roles r ON r.name=membership.value
 JOIN rbac_role_paths grant_path ON grant_path.role_id=r.row_id WHERE a.`+field+`=? AND grant_path.path=?)`, key, path).Scan(&allowed)
	return allowed, err
}
func (s Store) UserRoles(ctx context.Context, uid int64) (api.RBACUserRoles, error) {
	var user api.RBACUserRoles
	if uid < 0 || uid > 1<<53-1 {
		return user, api.ErrAbsent
	}
	r, err := s.Database.Runner(ctx)
	if err != nil {
		return user, err
	}
	// Selecting the identity before the outer role join preserves an empty
	// roles array and the original one-user cardinality for duplicate profiles.
	rows, err := r.QueryContext(ctx, `WITH identity AS MATERIALIZED (
 SELECT a.wire_id,a.uid,a.uuid,a.roles_json,p.username,p.nickname,p.avatar FROM `+identifier(s.Accounts.RoleMembershipSourceV1())+` a
 INNER JOIN `+identifier(s.Profiles.RoleIdentitySourceV1())+` p ON p.uuid=a.uuid WHERE a.uid=? LIMIT 1)
 SELECT i.wire_id,i.uid,i.uuid,i.username,i.nickname,i.avatar,`+roleColumns+`
 FROM identity i LEFT JOIN rbac_roles r ON r.name IN(SELECT value FROM json_each(i.roles_json)) ORDER BY r.row_id`, uid)
	if err != nil {
		return user, err
	}
	defer rows.Close()
	for rows.Next() {
		var wire string
		var id, uuid, name, creator, editor *string
		var created, edited *int64
		var permissions string
		var role api.RBACRole
		if err := rows.Scan(&wire, &user.UID, &user.UUID, &user.Username, &user.Nickname, &user.Avatar, &id, &role.Version, &uuid, &name, &role.Type, &role.Color, &role.Description, &creator, &editor, &created, &edited, &permissions); err != nil {
			return user, err
		}
		user.ID = json.RawMessage(wire)
		if user.Roles == nil {
			user.Roles = []api.RBACRole{}
		}
		if id == nil {
			continue
		}
		role.ID = json.RawMessage(*id)
		role.UUID = *uuid
		role.Name = *name
		role.Creator = *creator
		role.Editor = *editor
		role.Created = *created
		role.Edited = *edited
		if err := json.Unmarshal([]byte(permissions), &role.Permissions); err != nil {
			return user, err
		}
		user.Roles = append(user.Roles, role)
	}
	if err := rows.Err(); err != nil {
		return user, err
	}
	if user.ID == nil {
		return user, api.ErrAbsent
	}
	return user, nil
}
