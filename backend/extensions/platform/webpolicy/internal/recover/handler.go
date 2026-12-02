package recover

import (
	"io"
	"log/slog"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/unrolled/recovery"
)

func Recover(log *slog.Logger) func(http.Handler) http.Handler {
	mw := recovery.New(recovery.Options{Out: io.Discard})
	mw.SetPanicHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		transport.ReportResult(r.Context(), transport.RecoveredPanic)
		log.ErrorContext(transport.CompletionContext(r.Context()), "request panicked")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
	}))
	return mw.Handler
}
