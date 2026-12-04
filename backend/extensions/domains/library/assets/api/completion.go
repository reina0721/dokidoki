package api

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
)

type CompletionStore interface {
	RecordCompletion(context.Context, media.Completion) error
}

var ErrCompletion = errors.New("upload completion does not match its reservation")

func ValidCompletion(c media.Completion) bool {
	// The gateway issues opaque IDs, never capabilities or signed resource URLs.
	valid := func(s string) bool {
		return s != "" && len(s) <= 256 && strings.IndexFunc(s, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.')
		}) < 0
	}
	u, err := url.Parse(c.Playback)
	if err != nil || len(c.Playback) > 2048 || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return false
	}
	return c.Purpose == "video-stream" && valid(c.Owner) && valid(c.ReservationID) && valid(c.Object) && valid(c.Version) && c.Bytes >= 0
}
