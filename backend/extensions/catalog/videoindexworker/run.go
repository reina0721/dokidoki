package videoindexworker

import (
	"context"
	"io"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
)

func Run(ctx context.Context, diagnostics io.Writer) error {
	return assemble.Supervise(ctx, Catalog(), diagnostics)
}
