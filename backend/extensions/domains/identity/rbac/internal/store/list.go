package store

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
)

func safeSearchFilter(q api.SearchQuery, codeField, categoryField, descField string) datastore.Filter {
	var parts []datastore.Filter
	if q.Query != "" {
		parts = append(parts, datastore.Or(
			datastore.Contains(codeField, q.Query, true),
			datastore.Contains(descField, q.Query, true),
		))
	}
	if q.Category != "" {
		parts = append(parts, datastore.Eq(categoryField, q.Category))
	}
	return datastore.And(parts...)
}

func (r *RBAC) ListPermissions(ctx context.Context, q api.SearchQuery) ([]api.PermissionRecord, int64, error) {
	if r.Store == nil {
		return nil, 0, errors.New("rbac store unavailable")
	}
	if err := r.ensureSeededCatalog(ctx); err != nil {
		return nil, 0, err
	}
	col := r.Store.Collection(rbacPaths)
	filter := safeSearchFilter(q, "apiPath", "apiPathType", "apiPathDescription")
	start := time.Now()
	total, err := col.Count(ctx, filter)
	if r.Observer != nil {
		telemetry.RecordWork(ctx, r.Observer, "page", telemetry.PageWindow(int64(q.Page), int64(q.PageSize), 100), time.Since(start))
	}
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.PermissionRecord{}, 0, nil
	}
	var docs []permissionDoc
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createDateTime"), datastore.Desc("apiPathUuid")},
			Skip:  int64(q.Page-1) * int64(q.PageSize),
			Limit: int64(q.PageSize),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}

	codes := make([]string, 0, len(docs))
	for _, d := range docs {
		if d.Code != "" {
			codes = append(codes, d.Code)
		}
	}
	assignedSet := make(map[string]bool, len(codes))
	if len(codes) > 0 {
		var matchedRoles []struct {
			Permissions []string `store:"apiPathPermissions"`
		}
		if err := r.Store.Collection(rbacRoles).Find(
			ctx,
			datastore.In("apiPathPermissions", codes),
			datastore.FindOptions{Projection: []string{"apiPathPermissions"}},
			&matchedRoles,
		); err != nil {
			return nil, 0, err
		}
		for _, mr := range matchedRoles {
			for _, perm := range mr.Permissions {
				assignedSet[perm] = true
			}
		}
	}

	out := make([]api.PermissionRecord, 0, len(docs))
	for _, d := range docs {
		d.Assigned = assignedSet[d.Code]
		out = append(out, toPermissionRecord(d))
	}
	return out, total, nil
}

func (r *RBAC) ListRoles(ctx context.Context, q api.SearchQuery) ([]api.RoleRecord, int64, error) {
	if r.Store == nil {
		return nil, 0, errors.New("rbac store unavailable")
	}
	if err := r.ensureSeededCatalog(ctx); err != nil {
		return nil, 0, err
	}
	col := r.Store.Collection(rbacRoles)
	filter := safeSearchFilter(q, "roleName", "roleType", "roleDescription")
	start := time.Now()
	total, err := col.Count(ctx, filter)
	if r.Observer != nil {
		telemetry.RecordWork(ctx, r.Observer, "page", telemetry.PageWindow(int64(q.Page), int64(q.PageSize), 100), time.Since(start))
	}
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.RoleRecord{}, 0, nil
	}
	var docs []roleDoc
	if err := col.Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("createDateTime"), datastore.Desc("roleUuid")},
			Skip:  int64(q.Page-1) * int64(q.PageSize),
			Limit: int64(q.PageSize),
		},
		&docs,
	); err != nil {
		return nil, 0, err
	}
	out := make([]api.RoleRecord, 0, len(docs))
	roleNames := make([]string, 0, len(docs))
	for _, d := range docs {
		out = append(out, toRoleRecord(d))
		roleNames = append(roleNames, d.Name)
	}
	if hd, ok := r.Accounts.(roleHolderDirectory); ok && len(roleNames) > 0 {
		if counts, err := hd.CountByRoles(ctx, roleNames); err == nil {
			for i := range out {
				out[i].HolderCount = counts[out[i].Name]
			}
		}
	}
	return out, total, nil
}
