package profiles

import "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"

// RegisterIndexInspections describes this owner's read-only checks for maintenance releases.
func RegisterIndexInspections(out maintenance.IndexSink) error {
	return maintenance.AddIndexes(out,
		maintenance.Index{ID: "profiles.profile-uuid", Collection: "user-infos", Keys: maintenance.Equal("UUID"), Unique: true},
		maintenance.Index{ID: "profiles.profile-uid", Collection: "user-infos", Keys: maintenance.Equal("uid"), Unique: true},
		maintenance.Index{ID: "profiles.profile-username", Collection: "user-infos", Keys: maintenance.Equal("username"), Unique: true},
		maintenance.Index{ID: "profiles.settings-uuid", Collection: "user-settings", Keys: maintenance.Equal("UUID"), Unique: true},
		maintenance.Index{ID: "profiles.settings-uid", Collection: "user-settings", Keys: maintenance.Equal("uid"), Unique: true},
	)
}
