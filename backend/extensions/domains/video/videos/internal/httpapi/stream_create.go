package httpapi

import (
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
	return guard.Protect(true, writeTUSFailure, func(w http.ResponseWriter, r *http.Request, _ TransferSubject) (func(), bool) {
		return func() {
			location, err := stream.Reserve(r.Context(), r.Header.Get("Upload-Length"), r.Header.Get("Upload-Metadata"))
			if err != nil {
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
			io.WriteString(w, "true")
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
