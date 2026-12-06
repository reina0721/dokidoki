// Package asr defines vendor-neutral automatic speech recognition subtitle generation contracts.
package asr

import (
	"context"
	"errors"
	"time"
)

var ErrUnavailable = errors.New("automatic speech recognition unavailable")

type Request struct {
	AudioPath    string
	LanguageHint string
}

type Cue struct {
	Start time.Duration
	End   time.Duration
	Text  string
}

type Result struct {
	Language string
	WebVTT   string
	Cues     []Cue
}

type Transcriber interface {
	Transcribe(ctx context.Context, req Request) (Result, error)
}
