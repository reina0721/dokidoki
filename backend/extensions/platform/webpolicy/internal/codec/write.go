package codec

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

func Write(w http.ResponseWriter, reply any) {
	(*Requests)(nil).Write(w, reply)
}

func Encode(w http.ResponseWriter, reply any) {
	(*Requests)(nil).Encode(w, reply)
}

func (r *Requests) Write(w http.ResponseWriter, reply any) {
	w.Header().Set("Cache-Control", "no-store")
	r.Encode(w, reply)
}

func (r *Requests) Encode(w http.ResponseWriter, reply any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	var dst io.Writer = w
	observed := r != nil && r.used.Load()
	if observed {
		dst = jsonBody{w}
	}
	if err := json.NewEncoder(dst).Encode(reply); err != nil && observed {
		result := transport.EncodingFailure
		if err == failedWrite {
			result = transport.ResponseWriteFailure
		}
		r.report(w, result)
	}
}

var failedWrite = errors.New("JSON response write failed")

// json.Encoder prepares the complete document before calling Write. Mark a
// failure in the write itself without inspecting or retaining an external error.
type jsonBody struct{ dst io.Writer }

func (b jsonBody) Write(p []byte) (int, error) {
	n, err := b.dst.Write(p)
	if err != nil || n < len(p) {
		return n, failedWrite
	}
	return n, nil
}
