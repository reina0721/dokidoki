package invitations

import "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"

// RegisterIndexInspections describes this owner's read-only checks for maintenance releases.
func RegisterIndexInspections(out maintenance.IndexSink) error {
	return maintenance.AddIndexes(out,
		maintenance.Index{ID: "invitations.code", Collection: "user-invitation-codes", Keys: maintenance.Equal("invitationCode"), Unique: true},
	)
}
