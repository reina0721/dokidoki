package endpoint

import (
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
	read.Source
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
		writeSecret(jsonBody, w, nil, read.Denied)
	}
	return auth.Protect(false, reject, func(w http.ResponseWriter, r *http.Request, actor Subject) (func(), bool) {
		if available != nil {
			transport.ReportResult(r.Context(), transport.Failure(available))
			writeSecret(jsonBody, w, nil, available)
			return nil, false
		}
		return func() {
			result := read.Authorized(r.Context(), svc, recorder, policy, actor.UUID)
			switch {
			case !result.Admitted:
				transport.ReportResult(r.Context(), transport.BusinessFailure)
			case result.Err != nil:
				transport.ReportResult(r.Context(), transport.Failure(result.Err))
			default:
				transport.ReportResult(r.Context(), transport.Succeeded)
			}
			writeSecret(jsonBody, w, result.Values, result.Err)
		}, true
	})
}
