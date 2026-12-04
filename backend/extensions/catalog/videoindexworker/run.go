package videoindexworker

import (
	"context"
	settings "github.com/reina0721/dokidoki/backend/extensions/system/config"
	"io"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
)

func Run(ctx context.Context, diagnostics io.Writer) error {
	return assemble.Supervise(ctx, Catalog(), settings.TerminalDiagnostics(diagnostics))
}
