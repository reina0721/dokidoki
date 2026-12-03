package httpapi

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
)

func presentGroup(g *api.Group) map[string]any {
	if g == nil {
		return nil
	}
	out := map[string]any{}
	for key, v := range g.Extra {
		out[key] = v
	}
	if g.ID != nil {
		out["_id"] = g.ID
	}
	if g.Revision != nil {
		out["__v"] = g.Revision
	}
	if g.UUID != nil {
		out["feedGroupUuid"] = g.UUID
	}
	if g.Owner != nil {
		out["feedGroupCreatorUuid"] = g.Owner
	}
	if g.Name != nil {
		out["feedGroupName"] = g.Name
	}
	if g.Members != nil {
		out["uuidList"] = g.Members
	}
	if g.Cover != nil {
		out["customCover"] = g.Cover
	}
	if g.Edited != nil {
		out["editDateTime"] = g.Edited
	}
	if g.Created != nil {
		out["createDateTime"] = g.Created
	}
	if g.Updated != nil {
		out["isUpdatedAfterReview"] = g.Updated
	}
	return out
}
func presentGroups(rows []api.Group) []map[string]any {
	if rows == nil {
		return nil
	}
	out := make([]map[string]any, len(rows))
	for i := range rows {
		out[i] = presentGroup(&rows[i])
	}
	return out
}
