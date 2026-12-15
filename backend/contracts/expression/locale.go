package expression

import (
	"context"
	"slices"
)

type acceptedLocalesKey struct{}

// WithAcceptedLocales attaches an ordered preference list of canonical BCP-47
// locale tags to ctx.
func WithAcceptedLocales(ctx context.Context, locales []string) context.Context {
	if len(locales) == 0 {
		return context.WithValue(ctx, acceptedLocalesKey{}, []string{DefaultLocale})
	}
	copied := slices.Clone(locales)
	return context.WithValue(ctx, acceptedLocalesKey{}, copied)
}

// AcceptedLocales returns the negotiated locale preference chain from ctx,
// guaranteed to contain at least DefaultLocale.
func AcceptedLocales(ctx context.Context) []string {
	if ctx != nil {
		if locales, ok := ctx.Value(acceptedLocalesKey{}).([]string); ok && len(locales) > 0 {
			return locales
		}
	}
	return []string{DefaultLocale}
}
