package favorites

import "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"

// RegisterIndexInspections describes this owner's read-only checks for maintenance releases.
func RegisterIndexInspections(out maintenance.IndexSink) error {
	return maintenance.AddIndexes(out,
		maintenance.Index{ID: "favorites.id", Collection: "favorites", Keys: maintenance.Equal("favoritesId"), Unique: true},
		maintenance.Index{ID: "favorites.owner", Collection: "favorites", Keys: maintenance.Equal("creator")},
	)
}
