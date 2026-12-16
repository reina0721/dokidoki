package webpolicy

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/api"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/access"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/cors"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/locale"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/recover"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/responder"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/runtimepolicy"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy/internal/security"
)

type Settings = cors.Settings
type SecurityHeaderValues = security.HeaderValues
type SecurityHeaderProvider = security.Provider

func SchemaSpec() runtimecfg.SchemaSpec { return runtimepolicy.SchemaSpec() }

type SecurityHeaderProviders struct {
	provider SecurityHeaderProvider
}

func NewSecurityHeaderProviders() *SecurityHeaderProviders { return &SecurityHeaderProviders{} }
func (*SecurityHeaderProviders) Identity(SecurityHeaderProvider) string {
	return "security-headers"
}
func (s *SecurityHeaderProviders) AddSecurityHeaderProvider(p SecurityHeaderProvider) error {
	if p == nil || s.provider != nil {
		return errors.New("missing or duplicate security header provider")
	}
	s.provider = p
	return nil
}

func Load(ctx context.Context, s config.Section) (Settings, error) { return cors.Load(ctx, s) }
func Register(cfg Settings, out transport.Layers, log *slog.Logger) error {
	return BindAdmission(LayerInputs{Settings: cfg, Layers: out, Logger: log})
}

type LayerInputs struct {
	Settings        Settings
	Layers          transport.Layers
	ErrorHandlers   transport.FallbackErrorHandlers
	SecurityHeaders *SecurityHeaderProviders
	Logger          *slog.Logger
	Observer        telemetry.Observer
	RequestSource   api.RequestSource
	RuntimeCfg      runtimecfg.Reader
	Schemas         runtimecfg.SchemaSink
}

func BindAdmission(in LayerInputs) error {
	if in.Schemas != nil {
		if err := in.Schemas.AddSchema(runtimepolicy.SchemaSpec()); err != nil {
			return err
		}
		if err := in.Schemas.AddSchema(quota.UploadPolicySchemaSpec()); err != nil {
			return err
		}
	}
	localeWrap := locale.Middleware()
	var isTrustedProxy func(netip.Addr) bool
	if in.RequestSource != nil {
		if checker, ok := in.RequestSource.(interface{ IsTrustedProxy(netip.Addr) bool }); ok {
			isTrustedProxy = checker.IsTrustedProxy
		}
		baseLocale := localeWrap
		localeWrap = func(next http.Handler) http.Handler {
			return baseLocale(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				next.ServeHTTP(w, r.WithContext(in.RequestSource.Context(r)))
			}))
		}
	}
	var headerProvider SecurityHeaderProvider
	if in.SecurityHeaders != nil {
		headerProvider = in.SecurityHeaders.provider
	}
	secCfg := security.Config{
		HSTSHeader:        in.Settings.SecurityHSTSHeader,
		FrameOptions:      in.Settings.SecurityFrameOptions,
		ReferrerPolicy:    in.Settings.SecurityReferrerPolicy,
		PermissionsPolicy: in.Settings.SecurityPermissions,
		IsTrustedProxy:    isTrustedProxy,
	}
	var secMiddleware func(http.Handler) http.Handler
	var corsMiddleware func(http.Handler) http.Handler
	if in.RuntimeCfg != nil {
		dyn := runtimepolicy.NewReader(in.RuntimeCfg, runtimepolicy.DynamicPolicy{
			SecurityHSTSHeader:        in.Settings.SecurityHSTSHeader,
			SecurityFrameOptions:      in.Settings.SecurityFrameOptions,
			SecurityReferrerPolicy:    in.Settings.SecurityReferrerPolicy,
			SecurityPermissionsPolicy: in.Settings.SecurityPermissions,
		})
		secMiddleware = security.MiddlewareWithDynamicBase(secCfg, func(ctx context.Context) security.Config {
			cur := dyn.Get(ctx)
			return security.Config{
				HSTSHeader:        cur.SecurityHSTSHeader,
				FrameOptions:      cur.SecurityFrameOptions,
				ReferrerPolicy:    cur.SecurityReferrerPolicy,
				PermissionsPolicy: cur.SecurityPermissionsPolicy,
				IsTrustedProxy:    isTrustedProxy,
			}
		}, headerProvider)
		corsMiddleware = cors.CORSWithRuntime(in.Settings, func(ctx context.Context) []string {
			return dyn.Get(ctx).CORSAllowedOrigins
		})
	} else {
		secMiddleware = security.Middleware(secCfg, headerProvider)
		corsMiddleware = cors.CORS(in.Settings)
	}
	for _, l := range []transport.Layer{
		{ID: "access-log", Order: 10, Wrap: access.Observe(in.Logger, in.Observer)},
		{ID: "recovery", Order: 20, Wrap: recover.Recover(in.Logger)},
		{ID: "security-headers", Order: 25, Wrap: secMiddleware},
		{ID: "cors", Order: 30, Wrap: corsMiddleware},
		{ID: "locale", Order: 35, Wrap: localeWrap},
		{ID: "head", Order: 40, Wrap: middleware.GetHead},
		{ID: "request-timeout", Order: 50, SkipStreaming: true, Wrap: middleware.Timeout(20 * time.Second)},
	} {
		if err := in.Layers.AddLayer(l); err != nil {
			return err
		}
	}
	if in.ErrorHandlers != nil {
		if err := in.ErrorHandlers.AddErrorHandler(transport.FallbackErrorHandler{
			ID:     "webpolicy-json-errors",
			Handle: responder.FallbackError,
		}); err != nil {
			return err
		}
	}
	return nil
}
