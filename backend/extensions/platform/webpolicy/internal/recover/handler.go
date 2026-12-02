package recover

import (
	"io"
	"log/slog"
	"net/http"

	"github.com/unrolled/recovery"
)

func Recover(log *slog.Logger) func(http.Handler) http.Handler {
	mw := recovery.New(recovery.Options{Out: io.Discard})
	mw.SetPanicHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Error("request panicked", "method", r.Method, "path", r.URL.Path)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
	}))
	return mw.Handler
}
