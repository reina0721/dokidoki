// Package translate defines the vendor-neutral machine translation provider contract.
package translate

import "context"

// Request describes a single UGC text translation request.
type Request struct {
	Text       string
	SourceLang string // optional; empty requests auto-detection
	TargetLang string
}

// Result holds translated text and provider metadata.
type Result struct {
	TranslatedText     string
	DetectedSourceLang string
	Provider           string
}

// Translator is provided by external translation adapters ("translate.provider@1").
type Translator interface {
	Translate(ctx context.Context, req Request) (Result, error)
}
