package api

import (
	"context"
	"net/http"

	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/codec"
)

// JSON supplies the native request and response rules to route owners.
type JSON struct{ requests *codec.Requests }

// ResponseObservation is an optional companion to the v1 JSON port. Only the
// enclosing access layer tracks writers, for the lifetime of its request.
type ResponseObservation interface {
	Track(http.ResponseWriter, context.Context) func()
}

func NewObservedJSON() (JSON, ResponseObservation) {
	requests := new(codec.Requests)
	return JSON{requests: requests}, requests
}

func (JSON) Decode(w http.ResponseWriter, r *http.Request, dest any, domainErrors bool) (bool, bool) {
	return Decode(w, r, dest, domainErrors)
}
func (JSON) Read(w http.ResponseWriter, r *http.Request, dest any) bool { return Read(w, r, dest) }
func (j JSON) Write(w http.ResponseWriter, reply any)                   { j.requests.Write(w, reply) }
func (j JSON) Encode(w http.ResponseWriter, reply any)                  { j.requests.Encode(w, reply) }
