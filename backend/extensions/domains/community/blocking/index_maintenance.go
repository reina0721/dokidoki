package blocking

import "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"

// RegisterIndexInspections describes this owner's read-only checks for maintenance releases.
func RegisterIndexInspections(out maintenance.IndexSink) error {
	return maintenance.AddIndexes(out,
		maintenance.Index{ID: "blocking.created", Collection: "blocklists", Keys: []maintenance.Key{{Name: "createDateTime", Sort: -1}}},
		maintenance.Index{ID: "blocking.rule", Collection: "blocklists", Keys: maintenance.Equal("operatorUUID", "type", "value")},
		maintenance.Index{ID: "blocking.list", Collection: "blocklists", Keys: []maintenance.Key{{Name: "operatorUUID"}, {Name: "type"}, {Name: "createDateTime", Sort: -1}}},
	)
}
