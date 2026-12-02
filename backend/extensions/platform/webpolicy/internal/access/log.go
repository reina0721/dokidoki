package access

import (
	"log/slog"
	"net/http"

	"github.com/felixge/httpsnoop"
)

func AccessLog(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !log.Enabled(r.Context(), slog.LevelInfo) {
				next.ServeHTTP(w, r)
				return
			}
			m := httpsnoop.CaptureMetrics(next, w, r)
			log.Info("http request", "method", r.Method, "path", r.URL.Path, "status", m.Code, "duration", m.Duration)
		})
	}
}
