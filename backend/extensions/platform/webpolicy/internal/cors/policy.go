package cors

import (
	"context"
	"net"
	"net/http"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/responder"
	"github.com/rs/cors"
)

const defaultAllowedHeaders = "Authorization, Content-Type, Accept, Accept-Language, X-Client-Platform, X-Captcha-Token"

func CORS(cfg Settings) func(http.Handler) http.Handler {
	return CORSWithRuntime(cfg, nil)
}

// CORSWithRuntime constructs the CORS middleware with an optional dynamic allowed-origins supplier.
// When originsFn returns a non-nil slice, its sanitized valid origins replace cfg.AllowedOrigins.
func CORSWithRuntime(cfg Settings, originsFn func(context.Context) []string) func(http.Handler) http.Handler {
	methods := []string{"GET", "HEAD", "POST", "DELETE", "OPTIONS", "PATCH", "PUT", "CONNECT", "TRACE"}
	policy := cors.New(cors.Options{
		AllowedMethods: methods, AllowedHeaders: []string{"*", "Authorization", "Content-Type", "X-Client-Platform", "X-Captcha-Token"},
		ExposedHeaders: []string{"ETag", "Location", "Content-Range", "Accept-Ranges", "X-Robots-Tag"},
		AllowCredentials: true, OptionsPassthrough: true,
		AllowOriginRequestFunc: func(r *http.Request, origin string) bool {
			u, ok := AppOrigin(origin)
			if !ok {
				return false
			}
			allowedOrigins := cfg.AllowedOrigins
			if originsFn != nil {
				if dyn := originsFn(r.Context()); dyn != nil {
					allowedOrigins = sanitizeDynamicOrigins(dyn)
				}
			}
			if len(allowedOrigins) != 0 {
				return slices.Contains(allowedOrigins, strings.ToLower(origin))
			}
			host := strings.ToLower(u.Hostname())
			if u.Scheme == "https" && (strings.EqualFold(u.Host, r.Host) || cfg.RootDomain != "" && (host == cfg.RootDomain || strings.HasSuffix(host, "."+cfg.RootDomain))) {
				return true
			}
			if cfg.Environment == "dev" || cfg.Environment == "test" {
				if (u.Scheme == "http" || u.Scheme == "https") && (host == "localhost" || host == "tauri.localhost" || net.ParseIP(host).IsLoopback()) {
					return true
				}
				if (u.Scheme == "tauri" || u.Scheme == "capacitor") && host == "localhost" && u.Port() == "" {
					return true
				}
			}
			return false
		},
	})
	return func(next http.Handler) http.Handler {
		return policy.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			origin, method := r.Header.Get("Origin"), r.Method
			preflight := method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != ""
			if preflight {
				method = r.Header.Get("Access-Control-Request-Method")
				// rs/cors appends a combined Vary even when the origin is absent or denied.
				vary := h.Values("Vary")
				h["Vary"] = append(vary[:len(vary)-1:len(vary)-1], "Origin")
			}
			// Method negotiation belongs to the router, including extension methods.
			if origin != "" && !slices.Contains(methods, method) && policy.OriginAllowed(r) {
				h.Set("Access-Control-Allow-Origin", origin)
				h.Set("Access-Control-Allow-Credentials", "true")
			}
			if len(h.Values("Access-Control-Allow-Origin")) > 1 {
				h.Set("Access-Control-Allow-Origin", origin)
			}
			if preflight && origin != "" {
				if h.Get("Access-Control-Allow-Origin") == "" {
					transport.WriteError(responder.New(), w, r, locales.Catalog(), http.StatusForbidden, "http.forbidden", nil)
					return
				}
				h.Add("Vary", "Access-Control-Request-Method")
				h.Add("Vary", "Access-Control-Request-Headers")
				h.Set("Access-Control-Allow-Methods", "GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS")
				if requested := r.Header.Get("Access-Control-Request-Headers"); requested != "" {
					h.Set("Access-Control-Allow-Headers", requested)
				} else {
					h.Set("Access-Control-Allow-Headers", defaultAllowedHeaders)
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		}))
	}
}

func sanitizeDynamicOrigins(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		u, ok := AppOrigin(item)
		if !ok || strings.Contains(u.Host, "*") {
			continue
		}
		out = append(out, strings.ToLower(item))
	}
	return out
}
