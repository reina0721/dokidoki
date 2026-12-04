package datamaintain

import (
	"context"
	settings "github.com/reina0721/dokidoki/backend/extensions/system/config"
	"io"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
)

// Run executes the selected maintenance work and drains its owned resources.
func Run(ctx context.Context, diagnostics io.Writer) error {
	return assemble.RunOnce(ctx, Catalog(), settings.TerminalDiagnostics(diagnostics))
}
