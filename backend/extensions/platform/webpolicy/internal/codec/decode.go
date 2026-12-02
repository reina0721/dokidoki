package codec

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// Empty bodies are valid for cookie-only and SSR requests. A domain that handles
// DTO mismatches receives typed=false only after syntax, size and trailing content checks.
func Decode(w http.ResponseWriter, r *http.Request, dest any, domainErrors bool) (typed, proceed bool) {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	err := decoder.Decode(dest)
	if errors.Is(err, io.EOF) {
		return true, true
	}
	typed = err == nil
	if typed || domainErrors && decoder.InputOffset() > 0 {
		var trailing json.RawMessage
		err = decoder.Decode(&trailing)
		if errors.Is(err, io.EOF) {
			return typed, true
		}
	}
	var size *http.MaxBytesError
	if errors.As(err, &size) {
		http.Error(w, "Payload Too Large", http.StatusRequestEntityTooLarge)
	} else {
		http.Error(w, "Bad Request", http.StatusBadRequest)
	}
	return false, false
}

func Read(w http.ResponseWriter, r *http.Request, dest any) bool {
	_, ok := Decode(w, r, dest, false)
	return ok
}
