package records

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
)

// resolveMembers performs one indexed query, then restores the requested order.
func (g Repository) resolveMembers(ctx context.Context, uids []float64) ([]string, error) {
	if len(uids) == 0 {
		return []string{}, nil
	}
	rows, err := g.Accounts.UIDs(ctx, uids)
	if err != nil {
		return nil, err
	}
	matches := make(map[int64]string, len(uids))
	for _, user := range rows {
		if matches[user.UID] != "" || user.UUID == "" {
			return nil, api.ErrMembers
		}
		matches[user.UID] = user.UUID
	}
	members := make([]string, 0, len(uids))
	seen := make(map[string]bool)
	for _, uid := range uids {
		uuid := matches[int64(uid)]
		if uuid == "" {
			return nil, api.ErrMembers
		}
		if !seen[uuid] {
			seen[uuid] = true
			members = append(members, uuid)
		}
	}
	return members, nil
}
