package serverfull_test

import (
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	settings "github.com/reina0721/dokidoki/backend/extensions/system/config"
	"maps"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
)

// Exercise all aliases simultaneously in the complete release, with the
// existing native settings and independently parsed, equivalent policy JSON.
func TestFullReleaseVendorConfigurationAliases(t *testing.T) {
	pairs := []struct{ owner, canonical, legacy string }{
		{"integrations.imageupload.sign", "IMAGE_SIGNING_DEPENDENCY_POLICY", "DEPENDENCY_CFIMAGES_POLICY"},
		{"integrations.videoupload.create", "VIDEO_UPLOAD_DEPENDENCY_POLICY", "DEPENDENCY_CFSTREAM_POLICY"},
		{"integrations.videosearch.index", "VIDEO_INDEX_DEPENDENCY_POLICY", "DEPENDENCY_ELASTICVIDEO_POLICY"},
		{"integrations.secretreader.read", "SECRET_READ_DEPENDENCY_POLICY", "DEPENDENCY_AWSSECRETS_POLICY"},
		{"integrations.smtp.delivery", "EMAIL_DELIVERY_DEPENDENCY_POLICY", "DEPENDENCY_SMTP_POLICY"},
		{"integrations.secretreader.read", "AWS_STAGING_BACKEND_SECRET_ID", "AWS_SECRET_NAME"},
	}
	base := map[string]string{"SERVER_ENV": "prod", "SERVER_TLS_MODE": "proxy", "MONGODB_URI": "mongodb://127.0.0.1:1", "MONGODB_NAME": "fixture",
		"AWS_SECRET_REGION": "us-east-1", "AWS_SECRET_ACCESS_KEY": "fixture-id", "AWS_SECRET_ACCESS_SECRET": "private-fixture-aws",
		"CF_IMAGES_ENDPOINT_URL": "https://images.example.test/sign", "CF_IMAGES_TOKEN": "fixture", "CF_STREAM_TUS_ENDPOINT_URL": "https://video.example.test/upload", "CF_STREAM_TOKEN": "fixture",
		"ELASTICSEARCH_CLUSTER_HOST": "https://search.example.test:9200", "ELASTICSEARCH_ADMIN_USERNAME": "fixture", "ELASTICSEARCH_ADMIN_PASSWORD": "fixture", "ELASTICSEARCH_VIDEO_INDEX": "videos",
		"SMTP_ENDPOINT": "mail.example.test", "SMTP_PORT": "587", "SMTP_USER_NAME": "fixture", "SMTP_PASSWORD": "fixture", "DOKIDOKI_EMAIL_SENDER_ADDRESS": "sender@example.test"}
	both, old, newKeys := maps.Clone(base), maps.Clone(base), maps.Clone(base)
	for _, p := range pairs {
		left, right := `{"timeout":"1s","maxInFlight":2}`, `{"maxInFlight":2,"timeout":"1000ms"}`
		if p.legacy == "AWS_SECRET_NAME" {
			left, right = "opaque-physical-id", "opaque-physical-id"
		}
		both[p.canonical], both[p.legacy] = left, right
		old[p.legacy] = right
		newKeys[p.canonical] = left
	}
	build := func(in map[string]string) error {
		catalog := serverfull.Catalog()
		_, err := assemble.Build(t.Context(), catalog, serverfull.Select(catalog, in))
		return err
	}
	for _, in := range []map[string]string{old, newKeys, both} {
		if err := build(in); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range pairs {
		t.Run(p.canonical, func(t *testing.T) {
			for _, value := range []string{"", `{"timeout":"42s"}`} {
				cfg := maps.Clone(both)
				cfg[p.canonical] = value
				err := build(cfg)
				owner, field, ok := assemble.ConfigurationLocation(err)
				rawOwner, rawField := owner, field
				owner, field = settings.DiagnosticLocation(owner, field)
				expectedOwner := p.owner
				if p.canonical == "AWS_STAGING_BACKEND_SECRET_ID" {
					expectedOwner = "integrations.awssecrets.read"
				}
				if !ok || rawOwner != p.owner || owner != expectedOwner || field != p.canonical || err.Error() != `profile "serverfull": configuration `+rawOwner+": invalid field "+rawField {
					t.Fatalf("conflict produced %v", err)
				}
			}
		})
	}
}

// Capture the values passed by actual generated registration functions. An
// adapter may borrow the same gate for multiple sub-ports without reopening it.
type registeredBudgets map[dependency.Descriptor]dependency.Policy

func (b registeredBudgets) Open(d dependency.Descriptor, p dependency.Policy) (dependency.Gate, error) {
	if _, found := b[d]; found {
		return nil, fmt.Errorf("duplicate adapter budget for %s", d.Purpose)
	}
	b[d] = p
	return nil, nil
}
func TestSelectedAdaptersOpenFiveOwnerBudgets(t *testing.T) {
	cfg := map[string]string{"SERVER_ENV": "dev", "SERVER_TLS_MODE": "proxy", "MONGODB_URI": "mongodb://127.0.0.1:1", "MONGODB_NAME": "fixture"}
	want, got := registeredBudgets{}, registeredBudgets{}
	for i, v := range []struct{ purpose, label, key string }{
		{"image.sign", "", "IMAGE_SIGNING_DEPENDENCY_POLICY"},
		{"video.upload", "", "VIDEO_UPLOAD_DEPENDENCY_POLICY"},
		{"video.index", "", "VIDEO_INDEX_DEPENDENCY_POLICY"},
		{"secret.read", "", "SECRET_READ_DEPENDENCY_POLICY"},
		{"mail.deliver", "smtp", "EMAIL_DELIVERY_DEPENDENCY_POLICY"},
	} {
		cfg[v.key] = fmt.Sprintf(`{"maxInFlight":%d}`, i+1)
		want[dependency.Descriptor{Purpose: v.purpose, LegacyMetric: v.label}] = dependency.Policy{MaxInFlight: i + 1}
	}
	c := serverfull.Catalog()
	install := c.NewBindings
	c.NewBindings = func(c *assemble.Catalog) {
		install(c)
		c.Bindings["system.dependency.channels"] = func(s *assemble.Scope) error {
			if _, err := assemble.Require[telemetry.Observer](s, "telemetry.observe", 1); err != nil {
				return err
			}
			return assemble.Provide(s, "dependency.gates", 1, dependency.Factory(got))
		}
	}
	if _, err := assemble.Build(t.Context(), c, serverfull.Select(c, cfg)); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(got, want) {
		t.Fatal("logical budget, shared gate count, legacy selector or policy changed", got)
	}
}
