package serverfull_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
)

func TestFullProfileAssignsResourcesAndRemainingBusinessOnce(t *testing.T) {
	c := serverfull.Catalog()
	graph, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"domains.accounts.http",
		"domains.accounts.identifier",
		"domains.accounts.registration",
		"domains.accounts.setup",
		"domains.accounts.store",
		"domains.accounts.subject",
		"domains.avatars.http",
		"domains.blocking.http",
		"domains.blocking.setup",
		"domains.blocking.visibility",
		"domains.comments.http",
		"domains.comments.read",
		"domains.comments.setup",
		"domains.danmaku.http",
		"domains.danmaku.read",
		"domains.favorites.http",
		"domains.favorites.setup",
		"domains.feed.http",
		"domains.feedgroups.authors",
		"domains.feedgroups.http",
		"domains.greeting.http",
		"domains.history.http",
		"domains.history.setup",
		"domains.history.watch",
		"domains.invitations.claim",
		"domains.invitations.http",
		"domains.invitations.setup",
		"domains.probes.http",
		"domains.profiles.http",
		"domains.profiles.names",
		"domains.profiles.read",
		"domains.profiles.relationship-privacy",
		"domains.profiles.seed",
		"domains.profiles.setup",
		"domains.rbac.http",
		"domains.rbac.path",
		"domains.rbac.setup",
		"domains.relationships.http",
		"domains.relationships.read",
		"domains.stagingsecrets.http",
		"domains.tags.http",
		"domains.tags.projections",
		"domains.tags.setup",
		"domains.verification.http",
		"domains.verification.mail",
		"domains.verification.proof",
		"domains.verification.runtime",
		"domains.verification.setup",
		"domains.verification.templates",
		"domains.videos.management-http",
		"domains.videos.projections",
		"domains.videos.read",
		"domains.videos.read-http",
		"domains.videos.setup",
		"domains.videos.subject",
		"domains.videos.transfers",
		"domains.votes.http",
		"domains.votes.setup",
		"domains.votes.summary",
		"integrations.awssecrets.read",
		"integrations.cfimages.sign",
		"integrations.cfstream.create",
		"integrations.elasticvideo.index",
		"integrations.smtp.delivery",
		"platform.patterncheck.classify",
		"platform.sessionguard",
		"platform.sessionguard.cookies",
		"platform.validation.dto",
		"platform.webpolicy",
		"platform.webpolicy.json",
		"system.config.source",
		"system.http.accept",
		"system.mongo.adapters",
		"system.mongo.pool",
		"system.outboundhttp.client",
		"system.telemetry.logger",
	}
	if got := slices.Sorted(maps.Keys(graph.Units)); !slices.Equal(got, want) {
		t.Fatalf("selected owners %v, want %v", got, want)
	}
	for slot, owner := range map[string]string{
		"transport.http.routes@1": "system.http.accept", "transport.http.layers@1": "system.http.accept",
		"transport.http.probes@1": "domains.probes.http", "mongo.setup@1": "system.mongo.pool",
		"validation.rules@1": "platform.validation.dto",
	} {
		if got := graph.Hosts[slot]; got != owner {
			t.Errorf("%s has receiver %s, want %s", slot, got, owner)
		}
	}
	for _, pair := range []struct{ consumer, capability, provider string }{
		{"domains.videos.management-http", "mongo.database@1", "system.mongo.pool"},
		{"domains.videos.management-http", "transaction.within@1", "system.mongo.pool"},
		{"domains.videos.management-http", "telemetry.logger@1", "system.telemetry.logger"},
		{"domains.videos.transfers", "cfstream.create@1", "integrations.cfstream.create"},
		{"domains.videos.read-http", "elasticvideo.search@1", "integrations.elasticvideo.index"},
		{"domains.videos.management-http", "elasticvideo.write@1", "integrations.elasticvideo.index"},
		{"domains.videos.management-http", "tags.snapshot@1", "domains.tags.projections"},
		{"domains.videos.read-http", "votes.summary@1", "domains.votes.summary"},
		{"domains.comments.http", "videos.posting-author@1", "domains.videos.subject"},
		{"domains.danmaku.http", "videos.posting-author@1", "domains.videos.subject"},
		{"domains.votes.http", "accounts.session-lock@1", "domains.accounts.store"},
		{"domains.profiles.http", "blocking.visibility@1", "domains.blocking.visibility"},
		{"domains.avatars.http", "images.avatar@1", "integrations.cfimages.sign"},
		{"domains.feedgroups.http", "images.group-cover@1", "integrations.cfimages.sign"},
		{"domains.videos.transfers", "images.video-cover@1", "integrations.cfimages.sign"},
		{"domains.profiles.http", "relationships.following@1", "domains.relationships.read"},
		{"domains.relationships.http", "profiles.relationship-privacy@1", "domains.profiles.relationship-privacy"},
		{"domains.feed.http", "relationships.feed-authors@1", "domains.relationships.read"},
		{"domains.feed.http", "feedgroups.authors@1", "domains.feedgroups.authors"},
		{"domains.feed.http", "videos.feed-projection@1", "domains.videos.projections"},
		{"domains.history.http", "videos.history-lookup@1", "domains.videos.projections"},
		{"domains.blocking.http", "tags.block-list@1", "domains.tags.projections"},
		{"domains.videos.read-http", "history.watch@1", "domains.history.watch"},
		{"domains.videos.read-http", "blocking.visibility@1", "domains.blocking.visibility"},
		{"domains.videos.read-http", "relationships.following@1", "domains.relationships.read"},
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
