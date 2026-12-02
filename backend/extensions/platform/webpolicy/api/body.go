package api

import (
	"net/http"

	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/codec"
)

func Decode(w http.ResponseWriter, r *http.Request, dest any, domainErrors bool) (bool, bool) {
	return codec.Decode(w, r, dest, domainErrors)
}
func Read(w http.ResponseWriter, r *http.Request, dest any) bool { return codec.Read(w, r, dest) }
func Write(w http.ResponseWriter, reply any)                     { codec.Write(w, reply) }
func Encode(w http.ResponseWriter, reply any)                    { codec.Encode(w, reply) }
