package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/dlclark/regexp2/v2"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
)

type searchIndex struct {
	table, key string
	filters    [4]*string
}

func selectedRows(ctx context.Context, r Runner, idx searchIndex, page, size int64) ([]int64, int64, error) {
	filtered := false
	var patterns [4]*regexp2.Regexp
	for i, v := range idx.filters {
		if v == nil || *v == "" {
			continue
		}
		p, err := regexp2.Compile(*v, regexp2.IgnoreCase)
		if err != nil {
			return nil, 0, err
		}
		p.MatchTimeout = 100 * time.Millisecond
		patterns[i] = p
		filtered = true
	}
	offset := (page - 1) * size
	var count int64
	query := "SELECT row_id FROM " + idx.table + " ORDER BY row_id LIMIT ? OFFSET ?"
	var args = []any{size, offset}
	if filtered {
		query = "SELECT row_id," + idx.key + ",type,color,description FROM " + idx.table + " ORDER BY row_id"
		args = nil
	} else if err := r.QueryRowContext(ctx, "SELECT count(*) FROM "+idx.table).Scan(&count); err != nil {
		return nil, 0, err
	}
	rows, err := r.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if filtered {
			var values [4]*string
			if err = rows.Scan(&id, &values[0], &values[1], &values[2], &values[3]); err != nil {
				return nil, 0, err
			}
			matched := true
			for i, p := range patterns {
				if p == nil {
					continue
				}
				if values[i] == nil {
					matched = false
					break
				}
				matched, err = p.MatchString(*values[i])
				if err != nil {
					return nil, 0, err
				}
				if !matched {
					break
				}
			}
			if !matched {
				continue
			}
			count++
			if count-1 < offset || int64(len(ids)) >= size {
				continue
			}
		} else if err = rows.Scan(&id); err != nil {
			return nil, 0, err
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		return nil, 0, err
	}
	if count == 0 {
		return nil, 0, api.ErrAbsent
	}
	return ids, count, nil
}
func list[T any](ctx context.Context, s Store, q api.RBACSearch, idx searchIndex, read func(context.Context, Runner, string) ([]T, error)) (rows []T, total int64, err error) {
	start := time.Now()
	defer func() {
		if s.Observer == nil {
			return
		}
		telemetry.RecordWork(ctx, s.Observer, "page", telemetry.PageWindow(q.Page, q.PageSize, 100), time.Since(start))
		for _, v := range idx.filters {
			if v != nil && *v != "" {
				cause := err
				if errors.Is(cause, api.ErrAbsent) {
					cause = nil
				}
				telemetry.RecordQueryWork(ctx, s.Observer, start, cause)
				break
			}
		}
	}()
	err = s.Transactions.Within(ctx, func(tx context.Context) error {
		r, e := s.Database.Runner(tx)
		if e != nil {
			return e
		}
		ids, n, e := selectedRows(tx, r, idx, q.Page, q.PageSize)
		if e != nil {
			return e
		}
		total = n
		if len(ids) == 0 {
			rows = []T{}
			return nil
		}
		raw, e := json.Marshal(ids)
		if e != nil {
			return e
		}
		rows, e = read(tx, r, string(raw))
		return e
	})
	return
}

func (s Store) ListPaths(ctx context.Context, q api.RBACSearch) ([]api.RBACPath, int64, error) {
	idx := searchIndex{"rbac_paths", "path", [4]*string{&q.Path.Path, q.Path.Type, q.Path.Color, q.Path.Description}}
	return list(ctx, s, q, idx, func(ctx context.Context, r Runner, ids string) ([]api.RBACPath, error) {
		rows, err := r.QueryContext(ctx, `SELECT `+pathColumns+`,EXISTS(SELECT 1 FROM rbac_role_paths edge WHERE edge.path=p.path)
 FROM rbac_paths p WHERE p.row_id IN(SELECT value FROM json_each(?)) ORDER BY p.row_id`, ids)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []api.RBACPath{}
		for rows.Next() {
			var p api.RBACPath
			var wire string
			if err := rows.Scan(append(pathFields(&p, &wire), &p.IsAssignedOnce)...); err != nil {
				return nil, err
			}
			p.ID = json.RawMessage(wire)
			out = append(out, p)
		}
		return out, rows.Err()
	})
}
func (s Store) ListRoles(ctx context.Context, q api.RBACSearch) ([]api.RBACRole, int64, error) {
	idx := searchIndex{"rbac_roles", "name", [4]*string{&q.Role.Name, q.Role.Type, q.Role.Color, q.Role.Description}}
	return list(ctx, s, q, idx, func(ctx context.Context, r Runner, ids string) ([]api.RBACRole, error) {
		rows, err := r.QueryContext(ctx, "SELECT "+roleColumns+" FROM rbac_roles r WHERE r.row_id IN(SELECT value FROM json_each(?)) ORDER BY r.row_id", ids)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var roles []api.RBACRole
		byName := map[string]int{}
		for rows.Next() {
			role, err := readRole(rows)
			if err != nil {
				return nil, err
			}
			role.Paths = &[]api.RBACPath{}
			byName[role.Name] = len(roles)
			roles = append(roles, role)
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
		if err = rows.Close(); err != nil {
			return nil, err
		}
		// A path appears once per role, in path-definition order, even if an
		// imported permission array names it multiple times.
		edges, err := r.QueryContext(ctx, `SELECT r.name,`+pathColumns+` FROM rbac_roles r
 JOIN rbac_paths p ON p.path IN(SELECT edge.path FROM rbac_role_paths edge WHERE edge.role_id=r.row_id)
 WHERE r.row_id IN(SELECT value FROM json_each(?)) ORDER BY r.row_id,p.row_id`, ids)
		if err != nil {
			return nil, err
		}
		defer edges.Close()
		for edges.Next() {
			var name, wire string
			var p api.RBACPath
			if err := edges.Scan(append([]any{&name}, pathFields(&p, &wire)...)...); err != nil {
				return nil, err
			}
			p.ID = json.RawMessage(wire)
			paths := roles[byName[name]].Paths
			*paths = append(*paths, p)
		}
		return roles, edges.Err()
	})
}
