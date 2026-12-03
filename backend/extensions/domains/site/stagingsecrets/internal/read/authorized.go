package read

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
)

type Source interface {
	Staging(context.Context) (map[string]json.RawMessage, error)
}

type Result struct {
	Admitted bool
	Values   map[string]json.RawMessage
	Err      error
}

var readAction = audit.Define("stagingsecrets.read")

// Authorized runs after path and session authorization. Audit records the
// verified actor and the attempted operation, including a provider panic.
func Authorized(ctx context.Context, source Source, recorder audit.Recorder, policy admission.Policy, uuid string) Result {
	event := audit.Event{Action: readAction, Actor: audit.UUID(uuid)}
	if !admission.AllowOrigin(ctx, policy, admission.Secrets) {
		event.Outcome = audit.Denied
		audit.Emit(ctx, recorder, event)
		return Result{Err: Denied}
	}
	if recorder != nil {
		event.Outcome = audit.Allowed
		audit.Emit(ctx, recorder, event)
		event.Outcome = audit.Failed
		defer func() { audit.Emit(ctx, recorder, event) }()
	}
	values, err := source.Staging(ctx)
	if err != nil {
		return Result{Admitted: true, Err: err}
	}
	event.Outcome = audit.Succeeded
	return Result{Admitted: true, Values: values}
}
