package httpapi

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/read"
	"net/http"
)

func writeRead(w http.ResponseWriter, codec VideoCodec, reply read.Reply) { codec.Write(w, reply) }
