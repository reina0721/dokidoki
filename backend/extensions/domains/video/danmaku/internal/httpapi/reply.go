package httpapi

import "github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/playback"

type Reply struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Danmaku any    `json:"danmaku,omitempty"`
}

func Render(result playback.Result) Reply {
	out := Reply(result)
	if in, ok := result.Danmaku.(playback.Input); ok {
		out.Danmaku = Input(in)
	}
	return out
}
