package rbac

import "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"

// RegisterIndexInspections describes this owner's read-only checks for maintenance releases.
func RegisterIndexInspections(out maintenance.IndexSink) error {
	return maintenance.AddIndexes(out,
		maintenance.Index{ID: "rbac.api-path", Collection: "rbac-api-lists", Keys: maintenance.Equal("apiPath"), Unique: true},
		maintenance.Index{ID: "rbac.api-id", Collection: "rbac-api-lists", Keys: maintenance.Equal("apiPathUuid"), Unique: true},
		maintenance.Index{ID: "rbac.role-name", Collection: "rbac-roles", Keys: maintenance.Equal("roleName"), Unique: true},
		maintenance.Index{ID: "rbac.role-id", Collection: "rbac-roles", Keys: maintenance.Equal("roleUuid"), Unique: true},
	)
}
