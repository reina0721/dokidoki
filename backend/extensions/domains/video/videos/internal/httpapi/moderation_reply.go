package httpapi

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"net/http"
)

type videoIDInput struct {
	VideoID float64 `json:"videoId"`
}

func rejected(codec VideoCodec, message string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) { codec.Encode(w, map[string]any{"success": false, "message": message}) }
}
func prepared[T any](w http.ResponseWriter, r *http.Request, codec VideoCodec, invalid string, act func(T) (func(), bool)) (func(), bool) {
	var body T
	typed, ok := codec.Decode(w, r, &body, true)
	if !ok {
		return nil, false
	}
	if typed {
		if f, valid := act(body); valid {
			return f, true
		}
	}
	transport.ReportResult(r.Context(), transport.BusinessFailure)
	codec.Write(w, publication.Reply{Message: invalid})
	return nil, false
}
