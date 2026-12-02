package endpoint

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/stagingsecrets/internal/read"
)

// StagingSecrets supplies the deployment status and reads the staging configuration.
type StagingSecrets interface {
	Availability() error
	Staging(context.Context) (map[string]json.RawMessage, error)
}

type Subject = struct {
	UUID string
	UID  *int64
}
type Guard interface {
	Protect(bool, func(http.ResponseWriter), func(http.ResponseWriter, *http.Request, Subject) (func(), bool)) http.HandlerFunc
}
type JSON interface {
	Write(http.ResponseWriter, any)
}

func Handler(svc StagingSecrets, auth Guard, jsonBody JSON) http.HandlerFunc {
	return AuditedHandler(svc, auth, jsonBody, nil)
}

func AuditedHandler(svc StagingSecrets, auth Guard, jsonBody JSON, recorder audit.Recorder) http.HandlerFunc {
	return AdmittedHandler(svc, auth, jsonBody, recorder, nil)
}
func AdmittedHandler(svc StagingSecrets, auth Guard, jsonBody JSON, recorder audit.Recorder, policy admission.Policy) http.HandlerFunc {
	// Availability depends only on this instance's deployment configuration.
	var available error
	provider := reflect.ValueOf(svc)
	if !provider.IsValid() || (provider.Kind() == reflect.Pointer && provider.IsNil()) {
		available = read.Environment
	} else {
		available = svc.Availability()
	}

	reject := func(w http.ResponseWriter) {
		writeSecret(jsonBody, w, nil, read.Token)
	}
	return auth.Protect(false, reject, func(w http.ResponseWriter, r *http.Request, actor Subject) (func(), bool) {
		if available != nil {
			transport.ReportResult(r.Context(), transport.Failure(available))
			writeSecret(jsonBody, w, nil, available)
			return nil, false
		}
		return func() {
			if !admission.AllowOrigin(r.Context(), policy, admission.Secrets) {
				transport.ReportResult(r.Context(), transport.BusinessFailure)
				audit.Emit(r.Context(), recorder, audit.Event{Action: readAction, Actor: audit.UUID(actor.UUID), Outcome: audit.Denied})
				reject(w)
				return
			}
			values, err := verifiedRead(r.Context(), svc, recorder, actor)
			if err != nil {
				transport.ReportResult(r.Context(), transport.Failure(err))
			} else {
				transport.ReportResult(r.Context(), transport.Succeeded)
			}
			writeSecret(jsonBody, w, values, err)
		}, true
	})
}

var readAction = audit.Define("stagingsecrets.read")

// Protect invokes this action only after the path and session decisions. The
// deployment name and the contents of the secret never enter either event.
func verifiedRead(ctx context.Context, svc StagingSecrets, recorder audit.Recorder, actor Subject) (map[string]json.RawMessage, error) {
	if recorder == nil {
		return svc.Staging(ctx)
	}
	event := audit.Event{Action: readAction, Actor: audit.UUID(actor.UUID), Outcome: audit.Allowed}
	audit.Emit(ctx, recorder, event)
	event.Outcome = audit.Failed
	defer func() { audit.Emit(ctx, recorder, event) }()
	values, err := svc.Staging(ctx)
	if err == nil {
		event.Outcome = audit.Succeeded
	}
	return values, err
}
