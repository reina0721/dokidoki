package api

import (
	"context"
)

// Authors reads members of a group owned by the supplied principal.
type Authors interface {
	GroupAuthors(ctx context.Context, owner, group string) ([]string, error)
}
