package mailcopy

import "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/maillocale"

// NormalizeLocale applies the aliases accepted by the email API.
func NormalizeLocale(language string) string { return maillocale.Select(language).Tag() }
