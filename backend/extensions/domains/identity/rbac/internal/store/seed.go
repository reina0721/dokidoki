package store

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

//go:embed seed_catalog.json
var seedCatalogRaw []byte

type seedCatalog struct {
	Permissions []seedPermissionRow `json:"permissions"`
	Roles       []seedRoleRow       `json:"roles"`
}

type seedPermissionRow struct {
	ID          string `json:"id"`
	Code        string `json:"code"`
	Category    string `json:"category"`
	Color       string `json:"color"`
	Description string `json:"description"`
}

type seedRoleRow struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Category       string   `json:"category"`
	Color          string   `json:"color"`
	Description    string   `json:"description"`
	AllPermissions bool     `json:"allPermissions"`
	Permissions    []string `json:"permissions"`
}

const seedSystemActorID = "system:bootstrap"

func loadSeedCatalog() (seedCatalog, error) {
	var cat seedCatalog
	if err := json.Unmarshal(seedCatalogRaw, &cat); err != nil {
		return seedCatalog{}, err
	}
	return cat, nil
}

// ensureSeededCatalog idempotently populates and reconciles built-in canonical permissions
// and protected system roles when AutoSeed is enabled.
func (r *RBAC) ensureSeededCatalog(ctx context.Context) error {
	if r == nil || !r.AutoSeed || r.Store == nil || r.reconciled.Load() {
		return nil
	}

	pathsCol := r.Store.Collection(rbacPaths)
	rolesCol := r.Store.Collection(rbacRoles)

	cat, err := loadSeedCatalog()
	if err != nil {
		return err
	}
	now := clock.Now(r.Clock).UTC().UnixMilli()
	if now <= 0 {
		now = time.Now().UTC().UnixMilli()
	}

	permCount, err := pathsCol.Count(ctx, datastore.All())
	if err != nil {
		return err
	}
	roleCount, err := rolesCol.Count(ctx, datastore.All())
	if err != nil {
		return err
	}

	seededAny := false
	// Always reconcile missing canonical permissions (safe SetOnInsert upsert preserves admin edits).
	if len(cat.Permissions) > 0 && int(permCount) < len(cat.Permissions) {
		ops := make([]datastore.BulkOp, 0, len(cat.Permissions))
		for _, p := range cat.Permissions {
			mut := datastore.NewMutation().
				SetOnInsert("apiPathUuid", p.ID).
				SetOnInsert("apiPath", p.Code).
				SetOnInsert("creatorUuid", seedSystemActorID).
				SetOnInsert("lastEditorUuid", seedSystemActorID).
				SetOnInsert("createDateTime", now).
				SetOnInsert("editDateTime", now)
			if p.Category != "" {
				mut = mut.SetOnInsert("apiPathType", p.Category)
			}
			if p.Color != "" {
				mut = mut.SetOnInsert("apiPathColor", p.Color)
			}
			if p.Description != "" {
				mut = mut.SetOnInsert("apiPathDescription", p.Description)
			}
			ops = append(ops, datastore.BulkOp{
				Kind:     datastore.BulkUpdateOne,
				Filter:   datastore.Eq("apiPath", p.Code),
				Mutation: mut,
				Upsert:   true,
			})
		}
		if _, err := pathsCol.BulkWrite(ctx, ops, false); err != nil {
			return err
		}
		seededAny = true
	}

	allCodes := make([]string, 0, len(cat.Permissions))
	for _, p := range cat.Permissions {
		allCodes = append(allCodes, p.Code)
	}

	if roleCount == 0 && len(cat.Roles) > 0 {
		ops := make([]datastore.BulkOp, 0, len(cat.Roles))
		for _, role := range cat.Roles {
			perms := role.Permissions
			if role.AllPermissions {
				perms = allCodes
			}
			if perms == nil {
				perms = []string{}
			}
			mut := datastore.NewMutation().
				SetOnInsert("roleUuid", role.ID).
				SetOnInsert("roleName", role.Name).
				SetOnInsert("apiPathPermissions", perms).
				SetOnInsert("creatorUuid", seedSystemActorID).
				SetOnInsert("lastEditorUuid", seedSystemActorID).
				SetOnInsert("createDateTime", now).
				SetOnInsert("editDateTime", now)
			if role.Category != "" {
				mut = mut.SetOnInsert("roleType", role.Category)
			}
			if role.Color != "" {
				mut = mut.SetOnInsert("roleColor", role.Color)
			}
			if role.Description != "" {
				mut = mut.SetOnInsert("roleDescription", role.Description)
			}
			ops = append(ops, datastore.BulkOp{
				Kind:     datastore.BulkUpdateOne,
				Filter:   datastore.Eq("roleName", role.Name),
				Mutation: mut,
				Upsert:   true,
			})
		}
		if _, err := rolesCol.BulkWrite(ctx, ops, false); err != nil {
			return err
		}
		seededAny = true
	} else if roleCount > 0 && len(allCodes) > 0 {
		// Reconcile super_admin (allPermissions=true) so newly shipped canonical permissions are immediately usable on upgraded DBs.
		var saDoc roleDoc
		findErr := rolesCol.FindOne(ctx, datastore.Eq("roleName", "super_admin"), datastore.FindOneOptions{}, &saDoc)
		if findErr != nil && !errors.Is(findErr, datastore.ErrNotFound) {
			return findErr
		}
		if findErr == nil {
			have := make(map[string]struct{}, len(saDoc.Permissions))
			for _, c := range saDoc.Permissions {
				have[c] = struct{}{}
			}
			merged := append([]string(nil), saDoc.Permissions...)
			changed := false
			for _, code := range allCodes {
				if _, ok := have[code]; !ok {
					merged = append(merged, code)
					changed = true
				}
			}
			if changed {
				if _, err := rolesCol.UpdateOne(
					ctx,
					datastore.Eq("roleName", "super_admin"),
					datastore.NewMutation().Set("apiPathPermissions", merged).Set("editDateTime", now),
					false,
				); err != nil {
					return err
				}
				seededAny = true
			}
		}
	}

	r.reconciled.Store(true)
	if seededAny && r.Cache != nil {
		r.Cache.InvalidateAll()
	}
	return nil
}
