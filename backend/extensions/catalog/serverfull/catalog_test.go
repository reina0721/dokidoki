package serverfull_test

import (
	"context"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
)

func TestSMTPAliasOnlyInSelectedOwnerInput(t *testing.T) {
	const canonical = "DOKIDOKI_EMAIL_SENDER_ADDRESS"
	const suffix = "_EMAIL_SENDER_ADDRESS"
	const selector = "*" + suffix
	const smtp = "integrations.mail-delivery.send"
	c := serverfull.Catalog()
	r, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	for id, unit := range r.Units {
		if slices.Contains(unit.Config, selector) != (id == smtp) {
			t.Fatal("legacy sender selection has the wrong owner", id)
		}
	}
	if !slices.Contains(r.Units[smtp].Config, canonical) {
		t.Fatal("SMTP lost its canonical sender field")
	}
	c.NewBindings(&c)
	t.Chdir(t.TempDir())
	// Do not let a developer's deployment aliases influence the synthetic inputs.
	for _, pair := range os.Environ() {
		name, _, _ := strings.Cut(pair, "=")
		if strings.HasSuffix(strings.ToUpper(name), suffix) {
			t.Setenv(name, "")
			if err := os.Unsetenv(name); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.WriteFile(".env", []byte("DOKIDOKI_EMAIL_SENDER_ADDRESS=file@example.test\nKIRAKIRA_EMAIL_SENDER_ADDRESS=old@example.test\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(canonical, "")
	t.Setenv("SECOND_EMAIL_SENDER_ADDRESS", "old@example.test")
	read := func(keys []string) map[string]string {
		t.Helper()
		values, err := c.Source(t.Context(), keys)
		if err != nil {
			t.Fatal(err)
		}
		return values
	}
	keys := r.Units[smtp].Config
	if got := read(keys); got[selector] != "old@example.test" || got[canonical] != "" || got["KIRAKIRA_EMAIL_SENDER_ADDRESS"] != "" {
		t.Fatal("SMTP snapshot must contain the agreed input and honor the exported empty override")
	}
	if got := read([]string{canonical}); !maps.Equal(got, map[string]string{canonical: ""}) {
		t.Fatal("an exact-key consumer must not receive SMTP's alias expansion")
	}
	t.Setenv("SECOND_EMAIL_SENDER_ADDRESS", "different@example.test")
	if _, ok := read(keys)[selector]; ok {
		t.Fatal("a conflicting deployment alias supplied a guessed sender")
	}
	t.Setenv(canonical, "explicit@example.test")
	if read(keys)[canonical] != "explicit@example.test" {
		t.Fatal("conflicting aliases overwrote an explicit sender")
	}
}

func TestFullProfileAssignsResourcesAndRemainingBusinessOnce(t *testing.T) {
	c := serverfull.Catalog()
	graph, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"domains.accounts.adapter.mongo.profile-source",
		"domains.accounts.adapter.mongo.read-exports",
		"domains.accounts.adapter.mongo.setup",
		"domains.accounts.adapter.mongo.store",
		"domains.accounts.adapter.mongo.subject",
		"domains.accounts.http",
		"domains.accounts.identifier",
		"domains.accounts.passwords",
		"domains.accounts.registration",
		"domains.accounts.session-proof",
		"domains.assets.adapter.mongo.store",
		"domains.assets.avatars",
		"domains.assets.covers",
		"domains.assets.streams",
		"domains.avatars.http",
		"domains.blocking.adapter.mongo.incoming-setup",
		"domains.blocking.adapter.mongo.incoming-source",
		"domains.blocking.adapter.mongo.list",
		"domains.blocking.adapter.mongo.relations",
		"domains.blocking.adapter.mongo.rules",
		"domains.blocking.adapter.mongo.setup",
		"domains.blocking.adapter.mongo.writes",
		"domains.blocking.content-policy",
		"domains.blocking.http",
		"domains.blocking.list-http",
		"domains.blocking.mutations",
		"domains.comments.adapter.mongo.read",
		"domains.comments.adapter.mongo.setup",
		"domains.comments.adapter.mongo.write-store",
		"domains.comments.http",
		"domains.danmaku.adapter.mongo.read",
		"domains.danmaku.adapter.mongo.write-store",
		"domains.danmaku.http",
		"domains.favorites.adapter.mongo.repository",
		"domains.favorites.adapter.mongo.setup",
		"domains.favorites.http",
		"domains.feed.adapter.mongo.read",
		"domains.feed.http",
		"domains.feedgroups.adapter.mongo.authors",
		"domains.feedgroups.adapter.mongo.records",
		"domains.feedgroups.adapter.mongo.setup",
		"domains.feedgroups.http",
		"domains.feedgroups.repository",
		"domains.greeting.http",
		"domains.history.adapter.mongo.filter",
		"domains.history.adapter.mongo.setup",
		"domains.history.adapter.mongo.writer",
		"domains.history.filter-http",
		"domains.history.http",
		"domains.history.watch",
		"domains.invitations.adapter.mongo.read-exports",
		"domains.invitations.adapter.mongo.records",
		"domains.invitations.adapter.mongo.setup",
		"domains.invitations.claim",
		"domains.invitations.http",
		"domains.invitations.repository",
		"domains.probes.http",
		"domains.probes.require-writer",
		"domains.profiles.adapter.mongo.community-setup",
		"domains.profiles.adapter.mongo.community-source",
		"domains.profiles.adapter.mongo.composite",
		"domains.profiles.adapter.mongo.names",
		"domains.profiles.adapter.mongo.operations",
		"domains.profiles.adapter.mongo.public",
		"domains.profiles.adapter.mongo.public-author-setup",
		"domains.profiles.adapter.mongo.public-author-source",
		"domains.profiles.adapter.mongo.read-exports",
		"domains.profiles.adapter.mongo.relationship-privacy",
		"domains.profiles.adapter.mongo.seed",
		"domains.profiles.adapter.mongo.setup",
		"domains.profiles.adapter.mongo.video-setup",
		"domains.profiles.adapter.mongo.video-source",
		"domains.profiles.adapter.mongo.video-tag-payload",
		"domains.profiles.adapter.mongo.video-tag-setup",
		"domains.profiles.http",
		"domains.profiles.view-http",
		"domains.rbac.adapter.mongo.effective-paths",
		"domains.rbac.adapter.mongo.repository",
		"domains.rbac.adapter.mongo.setup",
		"domains.rbac.http",
		"domains.rbac.path",
		"domains.rbac.path-proof",
		"domains.relationships.adapter.mongo.list",
		"domains.relationships.adapter.mongo.read",
		"domains.relationships.adapter.mongo.writes",
		"domains.relationships.changes",
		"domains.relationships.http",
		"domains.relationships.list-http",
		"domains.relationships.pages",
		"domains.stagingsecrets.http",
		"domains.tags.adapter.mongo.block-documents",
		"domains.tags.adapter.mongo.repository",
		"domains.tags.adapter.mongo.setup",
		"domains.tags.http",
		"domains.tags.projections",
		"domains.tags.repository",
		"domains.verification.adapter.mongo.committed-delivery",
		"domains.verification.adapter.mongo.factor-storage",
		"domains.verification.adapter.mongo.setup",
		"domains.verification.http",
		"domains.verification.mail",
		"domains.verification.proof",
		"domains.verification.resources",
		"domains.verification.runtime",
		"domains.verification.templates",
		"domains.videos.adapter.mongo.feed-setup",
		"domains.videos.adapter.mongo.feed-source",
		"domains.videos.adapter.mongo.history-setup",
		"domains.videos.adapter.mongo.history-source",
		"domains.videos.adapter.mongo.index-intents",
		"domains.videos.adapter.mongo.publication-records",
		"domains.videos.adapter.mongo.read",
		"domains.videos.adapter.mongo.setup",
		"domains.videos.adapter.mongo.subject",
		"domains.videos.index-preparation",
		"domains.videos.management-http",
		"domains.videos.publication",
		"domains.videos.read-http",
		"domains.videos.transfers",
		"domains.votes.adapter.mongo.facts",
		"domains.votes.adapter.mongo.read-store",
		"domains.votes.adapter.mongo.setup",
		"domains.votes.http",
		"domains.votes.summary",
		"domains.votes.write-store",
		"integrations.image-upload.sign",
		"integrations.mail-delivery.send",
		"integrations.secret-reader.read",
		"integrations.video-search.index",
		"integrations.video-upload.reserve",
		"platform.audit.log-control",
		"platform.audit.recorder",
		"platform.expression.renderer",
		"platform.patterncheck.classify",
		"platform.sessionguard",
		"platform.sessionguard.cookies",
		"platform.validation.dto",
		"platform.webpolicy",
		"platform.webpolicy.admission",
		"platform.webpolicy.json",
		"system.auditstore.adapter.mongo.destination",
		"system.auditstore.sink",
		"system.config.source",
		"system.dependency.channels",
		"system.http.accept",
		"system.http.log-control",
		"system.http.metrics",
		"system.mongo.adapters",
		"system.mongo.pool",
		"system.mongo.readiness",
		"system.observability.runtime",
		"system.outboundhttp.client",
		"system.primitives.clock",
		"system.primitives.embedded-ids",
		"system.primitives.random",
		"system.telemetry.logger",
	}
	if got := slices.Sorted(maps.Keys(graph.Units)); !slices.Equal(got, want) {
		t.Fatalf("selected owners %v, want %v", got, want)
	}
	for slot, owner := range map[string]string{
		"transport.http.routes@1": "system.http.accept", "transport.http.layers@1": "system.http.accept",
		"transport.http.probes@1": "domains.probes.http", "mongo.setup@1": "system.mongo.pool",
		"validation.rules@1":         "platform.validation.dto",
		"expression.resources@1":     "platform.expression.renderer",
		"sessionguard.sessions@1":    "platform.sessionguard",
		"sessionguard.paths@1":       "platform.sessionguard",
		"http.private.log-command@1": "system.http.log-control",
	} {
		if got := graph.Hosts[slot]; got != owner {
			t.Errorf("%s has receiver %s, want %s", slot, got, owner)
		}
	}
	for _, pair := range []struct{ consumer, capability, provider string }{
		{"domains.accounts.registration", "accounts.uid-sequence@1", "domains.accounts.adapter.mongo.store"},
		{"domains.accounts.http", "accounts.session-rotation@1", "domains.accounts.adapter.mongo.store"},
		{"domains.verification.mail", "mail.delivery@2", "integrations.mail-delivery.send"},
		{"domains.invitations.claim", "invitations.records@1", "domains.invitations.adapter.mongo.records"},
		{"domains.invitations.repository", "invitations.records@1", "domains.invitations.adapter.mongo.records"},
		{"domains.accounts.http", "accounts.passwords@1", "domains.accounts.passwords"},
		{"domains.accounts.registration", "accounts.passwords@1", "domains.accounts.passwords"},
		{"domains.verification.http", "accounts.passwords@1", "domains.accounts.passwords"},
		{"domains.accounts.http", "admission.policy@1", "platform.webpolicy.admission"},
		{"domains.accounts.registration", "admission.policy@1", "platform.webpolicy.admission"},
		{"domains.verification.http", "admission.policy@1", "platform.webpolicy.admission"},
		{"domains.stagingsecrets.http", "admission.policy@1", "platform.webpolicy.admission"},
		{"domains.avatars.http", "admission.policy@1", "platform.webpolicy.admission"},
		{"domains.videos.transfers", "admission.policy@1", "platform.webpolicy.admission"},
		{"domains.feedgroups.http", "admission.policy@1", "platform.webpolicy.admission"},
		{"platform.sessionguard", "admission.policy@1", "platform.webpolicy.admission"},
		{"platform.webpolicy", "webpolicy.request-source@1", "platform.webpolicy.admission"},
		{"platform.audit.recorder", "audit.sink@1", "system.auditstore.sink"},
		{"system.auditstore.sink", "audit.destination@1", "system.auditstore.adapter.mongo.destination"},
		{"system.auditstore.sink", "transaction.boundary@1", "system.mongo.pool"},
		{"system.auditstore.sink", "telemetry.observe@1", "system.observability.runtime"},
		{"platform.audit.log-control", "audit.recorder@1", "platform.audit.recorder"},
		{"domains.accounts.session-proof", "accounts.subject@1", "domains.accounts.adapter.mongo.subject"},
		{"domains.rbac.path-proof", "rbac.path@1", "domains.rbac.path"},
		{"domains.rbac.path", "rbac.effective-paths@1", "domains.rbac.adapter.mongo.effective-paths"},
		{"domains.rbac.http", "rbac.repository@1", "domains.rbac.adapter.mongo.repository"},
		{"domains.videos.adapter.mongo.publication-records", "mongo.database@1", "system.mongo.pool"},
		{"domains.videos.publication", "videos.index-intents@1", "domains.videos.adapter.mongo.index-intents"},
		{"domains.videos.index-preparation", "video-search.projection@2", "integrations.video-search.index"},
		{"domains.probes.require-writer", "storage.write-readiness@1", "system.mongo.readiness"},
		{"domains.verification.templates", "expression.renderer@1", "platform.expression.renderer"},
		{"domains.verification.mail", "verification.templates@1", "domains.verification.templates"},
		{"domains.verification.mail", "telemetry.logger@1", "system.telemetry.logger"},
		{"domains.videos.publication", "transaction.boundary@1", "system.mongo.pool"},
		{"domains.videos.publication", "accounts.session-lock@1", "domains.accounts.adapter.mongo.store"},
		{"domains.videos.management-http", "videos.publication@2", "domains.videos.publication"},
		{"domains.videos.adapter.mongo.read", "profiles.video-source@1", "domains.profiles.adapter.mongo.video-source"},
		{"domains.videos.adapter.mongo.read", "profiles.video-tag-payload@1", "domains.profiles.adapter.mongo.video-tag-payload"},
		{"domains.videos.management-http", "telemetry.logger@1", "system.telemetry.logger"},
		{"system.http.metrics", "telemetry.metrics@1", "system.observability.runtime"},
		{"system.dependency.channels", "telemetry.observe@1", "system.observability.runtime"},
		{"integrations.image-upload.sign", "dependency.gates@1", "system.dependency.channels"},
		{"integrations.video-upload.reserve", "dependency.gates@1", "system.dependency.channels"},
		{"integrations.video-search.index", "dependency.gates@1", "system.dependency.channels"},
		{"domains.stagingsecrets.http", "secrets.read@1", "integrations.secret-reader.read"},
		{"integrations.secret-reader.read", "dependency.gates@1", "system.dependency.channels"},
		{"integrations.mail-delivery.send", "dependency.gates@1", "system.dependency.channels"},
		{"system.http.accept", "telemetry.observe@1", "system.observability.runtime"},
		{"platform.webpolicy", "telemetry.observe@1", "system.observability.runtime"},
		{"platform.webpolicy", "webpolicy.response-observation@1", "platform.webpolicy.json"},
		{"system.outboundhttp.client", "telemetry.observe@1", "system.observability.runtime"},
		{"system.mongo.pool", "telemetry.observe@1", "system.observability.runtime"},
		{"integrations.mail-delivery.send", "telemetry.observe@1", "system.observability.runtime"},
		{"domains.videos.transfers", "media.resumable-upload@2", "integrations.video-upload.reserve"},
		{"domains.assets.covers", "media.image-upload@1", "integrations.image-upload.sign"},
		{"domains.videos.transfers", "assets.video-stream@2", "domains.assets.streams"},
		{"domains.videos.read-http", "video-search.candidates@2", "integrations.video-search.index"},
		{"domains.videos.management-http", "video-search.projection@2", "integrations.video-search.index"},
		{"domains.videos.management-http", "tags.snapshot@1", "domains.tags.projections"},
		{"domains.videos.read-http", "votes.summary@1", "domains.votes.summary"},
		{"domains.comments.http", "videos.posting-author@1", "domains.videos.adapter.mongo.subject"},
		{"domains.danmaku.http", "videos.posting-author@1", "domains.videos.adapter.mongo.subject"},
		{"domains.votes.write-store", "accounts.session-lock@1", "domains.accounts.adapter.mongo.store"},
		{"domains.profiles.adapter.mongo.operations", "blocking.relations@1", "domains.blocking.adapter.mongo.relations"},
		{"domains.avatars.http", "assets.avatar@1", "domains.assets.avatars"},
		{"domains.feedgroups.http", "assets.group-cover@1", "domains.assets.covers"},
		{"domains.videos.transfers", "assets.video-cover@1", "domains.assets.covers"},
		{"domains.profiles.adapter.mongo.operations", "relationships.following@1", "domains.relationships.adapter.mongo.read"},
		{"domains.relationships.pages", "profiles.relationship-privacy@1", "domains.profiles.adapter.mongo.relationship-privacy"},
		{"domains.relationships.http", "relationships.changes@1", "domains.relationships.changes"},
		{"domains.relationships.list-http", "relationships.pages@1", "domains.relationships.pages"},
		{"domains.feed.http", "relationships.feed-authors@1", "domains.relationships.adapter.mongo.read"},
		{"domains.feed.http", "feedgroups.authors@1", "domains.feedgroups.adapter.mongo.authors"},
		{"domains.feed.http", "feed.content-page@1", "domains.feed.adapter.mongo.read"},
		{"domains.feed.adapter.mongo.read", "profiles.community-source@1", "domains.profiles.adapter.mongo.community-source"},
		{"domains.feed.adapter.mongo.read", "videos.feed-source@1", "domains.videos.adapter.mongo.feed-source"},
		{"domains.feedgroups.repository", "feedgroups.records@1", "domains.feedgroups.adapter.mongo.records"},
		{"domains.blocking.adapter.mongo.list", "tags.block-documents@1", "domains.tags.adapter.mongo.block-documents"},
		{"domains.history.filter-http", "history.search@1", "domains.history.adapter.mongo.filter"},
		{"domains.history.http", "history.merge@1", "domains.history.watch"},
		{"domains.blocking.list-http", "blocking.list-page@1", "domains.blocking.adapter.mongo.list"},
		{"domains.videos.read-http", "history.watch@1", "domains.history.watch"},
		{"domains.videos.read-http", "blocking.relations@1", "domains.blocking.adapter.mongo.relations"},
		{"domains.videos.read-http", "relationships.following@1", "domains.relationships.adapter.mongo.read"},
	} {
		if got := graph.Providers[pair.consumer][pair.capability]; got != pair.provider {
			t.Errorf("%s requires %s from %s, got %s", pair.consumer, pair.capability, pair.provider, got)
		}
	}
	c.NewBindings(&c)
	if c.Source == nil || len(c.Loaders) != 0 {
		t.Fatal("the full profile must use one shared source and scoped parsers")
	}
	for id, d := range graph.Units {
		if (c.SectionLoaders[id] != nil) != (d.Load != "") || (c.Bindings[id] != nil) != (d.Load == "") {
			t.Errorf("unit %s has a stale parser or register binding", id)
		}
	}
}

func TestFullPrimitiveConsumers(t *testing.T) {
	c := serverfull.Catalog()
	g, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct {
		capability, provider string
		consumers            []string
	}{
		{"random.bytes@1", "system.primitives.random", []string{
			"domains.assets.avatars",
			"domains.assets.covers",
			"domains.assets.streams",
			"domains.feedgroups.http",
			"domains.rbac.http",
			"domains.verification.http",
			"system.primitives.embedded-ids",
		}},
		{"random.strings@1", "system.primitives.random", []string{
			"domains.accounts.http",
			"domains.accounts.registration",
			"domains.invitations.http",
			"domains.profiles.http",
			"domains.verification.http",
		}},
		{"time.clock@1", "system.primitives.clock", []string{
			"domains.accounts.http",
			"domains.accounts.registration",
			"domains.assets.avatars",
			"domains.assets.covers",
			"domains.assets.streams",
			"domains.blocking.mutations",
			"domains.comments.adapter.mongo.write-store",
			"domains.danmaku.http",
			"domains.favorites.http",
			"domains.feedgroups.repository",
			"domains.history.http",
			"domains.invitations.http",
			"domains.profiles.adapter.mongo.operations",
			"domains.profiles.http",
			"domains.rbac.http",
			"domains.relationships.changes",
			"domains.tags.repository",
			"domains.verification.runtime",
			"domains.videos.management-http",
			"domains.videos.publication",
			"domains.videos.read-http",
			"domains.votes.write-store",
			"platform.audit.recorder",
			"platform.sessionguard.cookies",
			"platform.webpolicy.admission",
			"system.auditstore.adapter.mongo.destination",
			"system.primitives.embedded-ids",
		}},
		{"time.wait@1", "system.primitives.clock", []string{
			"domains.verification.adapter.mongo.committed-delivery",
		}},
	} {
		var actual []string
		for consumer, deps := range g.Providers {
			provider, ok := deps[want.capability]
			if !ok {
				continue
			}
			if provider != want.provider {
				t.Errorf("%s resolves %s to %s, want %s", consumer, want.capability, provider, want.provider)
			}
			actual = append(actual, consumer)
		}
		slices.Sort(actual)
		if !slices.Equal(actual, want.consumers) {
			t.Errorf("%s consumers = %v, want %v", want.capability, actual, want.consumers)
		}
	}
}

func TestFullReadinessRequiresItsWriterBeforeConfiguration(t *testing.T) {
	c := serverfull.Catalog()
	graph, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	var contributors []string
	for owner, unit := range graph.Units {
		for _, contribution := range unit.Contributes {
			if contribution.Slot == "transport.http.probes" {
				for _, id := range contribution.IDs {
					contributors = append(contributors, owner+"/"+id)
				}
			}
		}
	}
	if !slices.Equal(contributors, []string{"domains.probes.require-writer/storage.write"}) {
		t.Fatalf("unexpected full readiness contributors: %v", contributors)
	}
	c.Profile.Selected = slices.DeleteFunc(slices.Clone(c.Profile.Selected), func(id string) bool {
		return id == "system.mongo.readiness"
	})
	plan, err := assemble.Build(t.Context(), c, func(context.Context, []string) (map[string]string, error) {
		t.Fatal("missing writer reached configuration")
		return nil, nil
	})
	if err == nil || !strings.Contains(err.Error(), "domains.probes.require-writer requires storage.write-readiness@1") || len(plan.Units) != 0 {
		t.Fatalf("missing writer did not fail before binding the listener: %v", err)
	}
}

func TestMailCopyConfigurationFollowsMailSelection(t *testing.T) {
	c := serverfull.Catalog()
	for _, withMail := range []bool{true, false} {
		if !withMail {
			c.Profile.Selected = slices.DeleteFunc(slices.Clone(c.Profile.Selected), func(id string) bool {
				return id == "domains.verification.http" || id == "domains.verification.mail"
			})
		}
		g, err := assemble.Resolve(c.Profile, c.Manifests)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := g.Units["domains.verification.proof"]; !ok {
			t.Fatal("proof provider must remain selected in both releases")
		}
		var owners []string
		for id, unit := range g.Units {
			if slices.Contains(unit.Config, "VERIFICATION_MAIL_EXPIRY_COPY") {
				owners = append(owners, id)
			}
		}
		if withMail && !slices.Equal(owners, []string{"domains.verification.mail"}) || !withMail && len(owners) != 0 {
			t.Fatalf("mail selected=%v, copy configuration owners=%v", withMail, owners)
		}
	}
}

func TestFullMailBindsItsOwnResourcesBeforeSending(t *testing.T) {
	c := serverfull.Catalog()
	g, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"domains.verification.resources", "platform.expression.renderer", "domains.verification.templates", "domains.verification.mail"}
	last := -1
	for _, unit := range want {
		pos := slices.Index(g.Order, unit)
		if pos <= last {
			t.Fatalf("preparation order for %s: %v", unit, g.Order)
		}
		last = pos
	}
	var ids []string
	for _, item := range g.Units["domains.verification.resources"].Contributes {
		if item.Slot == "expression.resources" {
			ids = append(ids, item.IDs...)
		}
	}
	if len(g.Units["domains.verification.resources"].Requires) != 0 || !slices.Equal(ids, []string{"verification.mail"}) {
		t.Fatal("verification resources must be independent of the renderer and contribute only their own scope")
	}
	for consumer, needs := range g.Providers {
		if _, usesRenderer := needs["expression.renderer@1"]; usesRenderer && consumer != "domains.verification.templates" {
			t.Fatalf("unexpected renderer consumer %s", consumer)
		}
	}
}
