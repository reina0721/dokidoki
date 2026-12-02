package api

import "net/http"

// JSON supplies the native request and response rules to route owners.
type JSON struct{}

func (JSON) Decode(w http.ResponseWriter, r *http.Request, dest any, domainErrors bool) (bool, bool) {
	return Decode(w, r, dest, domainErrors)
}
func (JSON) Read(w http.ResponseWriter, r *http.Request, dest any) bool { return Read(w, r, dest) }
func (JSON) Write(w http.ResponseWriter, reply any)                     { Write(w, reply) }
func (JSON) Encode(w http.ResponseWriter, reply any)                    { Encode(w, reply) }
