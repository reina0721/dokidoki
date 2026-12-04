package serverfull_test

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/datamaintain"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
	"github.com/reina0721/dokidoki/backend/extensions/internal/deployment"
)

func TestSelectedDeploymentInputs(t *testing.T) {
	site := serverfull.Catalog()
	base := map[string]string{"DATABASE_NAME": "fixture", "DATABASE_URI": "mongodb://localhost:27017", "SERVER_TLS_MODE": "proxy"}
	build := func(c assemble.Catalog, v map[string]string) error {
		var src assemble.LoadConfig = func(_ context.Context, keys []string) (map[string]string, error) {
			return deployment.Select(v, keys), nil
		}
		if c.Profile.ID == site.Profile.ID {
			src = serverfull.Configuration(c, src)
		}
		_, err := assemble.Build(t.Context(), c, src)
		return err
	}
	for _, p := range []struct{ old, key string }{
		{"MONGODB_URI", "DATABASE_URI"}, {"MONGODB_NAME", "DATABASE_NAME"}, {"MONGODB_MAX_POOL_SIZE", "DATABASE_MAX_POOL_SIZE"}, {"MONGODB_TIMEOUT", "DATABASE_TIMEOUT"}, {"MONGODB_USERNAME", "DATABASE_USERNAME"}, {"MONGODB_PASSWORD", "DATABASE_PASSWORD"}, {"MONGODB_TLS_CA_BASE64", "DATABASE_TLS_CA_BASE64"}, {"MONGODB_TLS_CERT_BASE64", "DATABASE_TLS_CERT_BASE64"}, {"MONGODB_TLS_KEY_BASE64", "DATABASE_TLS_KEY_BASE64"},
		{"MONGO_MAINTENANCE_MODE", "MAINTENANCE_MODE"}, {"MONGO_MAINTENANCE_REPAIR", "MAINTENANCE_REPAIR"}, {"MONGO_MAINTENANCE_REPORT", "MAINTENANCE_REPORT"},
		{"TELEMETRY_ZIPKIN_URL", "TELEMETRY_TRACE_ENDPOINT"},
		{"CF_IMAGES_ENDPOINT_URL", "IMAGE_UPLOAD_ENDPOINT"}, {"CF_IMAGES_TOKEN", "IMAGE_UPLOAD_BEARER_TOKEN"}, {"CF_STREAM_TUS_ENDPOINT_URL", "VIDEO_UPLOAD_ENDPOINT"}, {"CF_STREAM_TOKEN", "VIDEO_UPLOAD_BEARER_TOKEN"},
		{"ELASTICSEARCH_CLUSTER_HOST", "VIDEO_SEARCH_ENDPOINTS"}, {"ELASTICSEARCH_VIDEO_INDEX", "VIDEO_SEARCH_TARGET"}, {"ELASTICSEARCH_ADMIN_USERNAME", "VIDEO_SEARCH_SHARED_USER"}, {"ELASTICSEARCH_ADMIN_PASSWORD", "VIDEO_SEARCH_SHARED_PASSWORD"}, {"ELASTICSEARCH_READ_USERNAME", "VIDEO_SEARCH_READ_USER"}, {"ELASTICSEARCH_READ_PASSWORD", "VIDEO_SEARCH_READ_PASSWORD"}, {"ELASTICSEARCH_WRITE_USERNAME", "VIDEO_SEARCH_WRITE_USER"}, {"ELASTICSEARCH_WRITE_PASSWORD", "VIDEO_SEARCH_WRITE_PASSWORD"},
		{"SMTP_ENDPOINT", "MAIL_DELIVERY_HOST"}, {"SMTP_PORT", "MAIL_DELIVERY_PORT"}, {"SMTP_USER_NAME", "MAIL_DELIVERY_USER"}, {"SMTP_PASSWORD", "MAIL_DELIVERY_PASSWORD"}, {"DOKIDOKI_EMAIL_SENDER_ADDRESS", "MAIL_FROM_ADDRESS"}, {"CUSTOM_EMAIL_SENDER_ADDRESS", "MAIL_FROM_ADDRESS"},
		{"AWS_SECRET_REGION", "SECRET_LOCATION"}, {"AWS_SECRET_ACCESS_KEY", "SECRET_ACCESS_ID"}, {"AWS_SECRET_ACCESS_SECRET", "SECRET_ACCESS_KEY"}, {"AWS_SECRET_NAME", "SECRET_RESOURCE_BINDINGS"}, {"AWS_STAGING_BACKEND_SECRET_ID", "SECRET_RESOURCE_BINDINGS"},
	} {
		t.Run(p.old, func(t *testing.T) {
			inputs := maps.Clone(base)
			inputs[p.old] = "historic-private"
			inputs[p.key] = "modern-private"
			c := site
			if strings.HasPrefix(p.key, "MAINTENANCE_") {
				c = datamaintain.Catalog()
			}
			if p.key == "SECRET_RESOURCE_BINDINGS" {
				inputs[p.key] = `{"console.staging-backend":"modern-private"}`
			}
			err := build(c, inputs)
			_, field, ok := assemble.ConfigurationLocation(err)
			if !ok || field != p.key || strings.Contains(err.Error(), "private") {
				t.Fatalf("unsafe conflict for %s: %v", p.old, err)
			}
		})
	}
	for _, values := range []map[string]string{
		{"DATABASE_NAME": "fixture", "DATABASE_URI": "mongodb://localhost:27017", "SERVER_TLS_MODE": "proxy"},
		{"MONGODB_NAME": "fixture", "MONGODB_URI": "mongodb://localhost:27017", "SERVER_TLS_MODE": "proxy"},
		{"DATABASE_NAME": "fixture", "MONGODB_NAME": "fixture", "DATABASE_URI": "mongodb://localhost:27017", "MONGODB_TIMEOUT": "8000ms", "DATABASE_TIMEOUT": "8s", "MONGODB_MAX_POOL_SIZE": "0100", "DATABASE_MAX_POOL_SIZE": "100", "SERVER_TLS_MODE": "proxy"},
	} {
		if err := build(site, values); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLegacyResourcesAreScopedToConsoleRelease(t *testing.T) {
	inputs := map[string]string{"AWS_SECRET_NAME": "", "AWS_STAGING_BACKEND_SECRET_ID": "native-private-id"}
	const primary = "PREVIOUS_RESOURCE_BINDINGS"
	const fallback = "PREVIOUS_RESOURCE_BINDINGS_FALLBACK"
	c := serverfull.Catalog()
	for _, removed := range []string{"", "domains.stagingsecrets.http", "integrations.secretreader.read"} {
		sub := c
		sub.Profile.Selected = slices.DeleteFunc(slices.Clone(c.Profile.Selected), func(id string) bool { return id == removed })
		projected, err := serverfull.Select(sub, inputs)(t.Context(), []string{primary, fallback})
		if err != nil {
			t.Fatal(err)
		}
		if removed != "" {
			if len(projected) != 0 {
				t.Fatal("scalar escaped the selected deployment")
			}
			continue
		}
		if projected[primary] != `{"console.staging-backend":"native-private-id"}` || projected[fallback] != `{"console.staging-backend":""}` {
			t.Fatal("lost explicit empty or resource")
		}
	}
}

func TestSiteUsesTheSelectedConfigurationSource(t *testing.T) {
	c := serverfull.Catalog()
	bindings, reads := 0, 0
	c.NewBindings = func(c *assemble.Catalog) {
		bindings++
		c.Source = func(ctx context.Context, keys []string) (map[string]string, error) {
			reads++
			if !slices.Equal(keys, []string{"PREVIOUS_RESOURCE_BINDINGS"}) {
				t.Fatal(keys)
			}
			return map[string]string{keys[0]: "embedded-resource"}, ctx.Err()
		}
	}
	selected := serverfull.Configuration(c, nil)
	got, err := selected(t.Context(), []string{"PREVIOUS_RESOURCE_BINDINGS"})
	if err != nil || got["PREVIOUS_RESOURCE_BINDINGS"] != `{"console.staging-backend":"embedded-resource"}` || reads != 1 || bindings != 1 {
		t.Fatal("selected source or single snapshot lost", bindings, reads, err)
	}
	if serverfull.Configuration(assemble.Catalog{}, nil) != nil {
		t.Fatal("unexpected implicit configuration source")
	}
}
