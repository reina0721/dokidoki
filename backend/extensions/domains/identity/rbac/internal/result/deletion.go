package result

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
)

func Deleted(d api.Deletion) audit.Outcome {
	switch d {
	case api.DeletionMatched:
		return audit.Succeeded
	case api.DeletionUnchanged:
		return audit.Unchanged
	default:
		return audit.Unconfirmed
	}
}
