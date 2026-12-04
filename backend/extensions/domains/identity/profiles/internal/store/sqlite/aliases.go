package sqlite

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"strconv"
)

// Keep physical alias provenance separately. Historical text IDs can look like
// a generated hex identifier while retaining different tag-search JSON.
func AliasSchema() []string {
	return []string{
		`CREATE TABLE profile_wire_aliases(uuid TEXT NOT NULL,field TEXT NOT NULL,path TEXT NOT NULL,PRIMARY KEY(uuid,path)) STRICT`,
		`CREATE TRIGGER profile_wire_alias_delete AFTER DELETE ON profiles BEGIN DELETE FROM profile_wire_aliases WHERE uuid=OLD.uuid; END`,
	}
}
func recordAliases(ctx context.Context, run Runner, uuid string, created bool, patch profile.Fields) error {
	if created {
		if _, e := run.ExecContext(ctx, "INSERT INTO profile_wire_aliases VALUES(?,'','$')", uuid); e != nil {
			return e
		}
	}
	for k, value := range patch {
		items, ok := value.([]map[string]any)
		if !ok {
			continue
		}
		if _, e := run.ExecContext(ctx, "DELETE FROM profile_wire_aliases WHERE uuid=? AND field=?", uuid, k); e != nil {
			return e
		}
		for i, item := range items {
			if _, ok := item["_id"].(string); !ok {
				continue
			}
			path := "$." + strconv.Quote(k) + "[" + strconv.Itoa(i) + "]"
			if _, e := run.ExecContext(ctx, "INSERT INTO profile_wire_aliases VALUES(?,?,?)", uuid, k, path); e != nil {
				return e
			}
		}
	}
	return nil
}
