package httpapi

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"io"
	"net/http"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/transfers"
)

type TransferSubject = struct {
	UUID string
	UID  *int64
}
type TransferGuard interface {
	Protect(bool, func(http.ResponseWriter), func(http.ResponseWriter, *http.Request, TransferSubject) (func(), bool)) http.HandlerFunc
}

func CreateStream(guard TransferGuard, stream transfers.Stream) http.HandlerFunc {
	return AdmitStream(guard, stream, nil)
}
func AdmitStream(guard TransferGuard, stream transfers.Stream, policy admission.Policy) http.HandlerFunc {
	return guard.Protect(true, writeTUSFailure, func(w http.ResponseWriter, r *http.Request, actor TransferSubject) (func(), bool) {
		return func() {
			var verified admission.Subject
			if actor.UID != nil {
				verified = admission.VerifiedUID(*actor.UID)
			}
			release, ok := admission.BeginSigning(r.Context(), policy, verified)
			if !ok {
				transport.ReportResult(r.Context(), transport.BusinessFailure)
				writeTUSFailure(w)
				return
			}
			defer release()
			location, err := stream.ReserveFor(r.Context(), actor.UID, r.Header.Get("Upload-Length"), r.Header.Get("Upload-Metadata"))
			if err != nil {
				transport.ReportResult(r.Context(), transport.Failure(err))
				writeTUSFailure(w)
				return
			}
			w.Header().Set("Location", location)
			w.Header().Set("Access-Control-Expose-Headers", "Location")
			w.Header().Set("Access-Control-Allow-Headers", "*")
			if r.Header.Get("Origin") == "" {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			if n, err := io.WriteString(w, "true"); err != nil || n != len("true") {
				transport.ReportResult(r.Context(), transport.ResponseWriteFailure)
			} else {
				transport.ReportResult(r.Context(), transport.Succeeded)
			}
		}, true
	})
}

func writeTUSFailure(w http.ResponseWriter) {
	w.Header().Del("Access-Control-Allow-Origin")
	w.Header().Del("Access-Control-Allow-Credentials")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	io.WriteString(w, "Internal Server Error")
}
