package maildeliveryops_test

import (
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/maildeliveryops"
	"github.com/reina0721/dokidoki/backend/extensions/catalog/serverfull"
)

func TestMailDeliveryReviewUsesIsolatedSelection(t *testing.T) {
	c := maildeliveryops.Catalog()
	graph, err := assemble.Resolve(c.Profile, c.Manifests)
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Units) != 5 {
		t.Fatal("unexpected operation dependencies", len(graph.Units))
	}
	const ledger = "domains.verification.adapter.mongo.delivery-statements"
	const ops = "domains.verification.delivery-ops"
	if graph.Providers[ops]["verification.delivery-statements@1"] != ledger || graph.Providers[ledger]["mongo.database@1"] != "system.mongo.pool" {
		t.Fatal("receipt access bypasses the domain ledger")
	}
	full := serverfull.Catalog()
	if slices.Contains(full.Profile.Selected, ops) {
		t.Fatal("public server selected manual operation")
	}
	site, err := assemble.Resolve(full.Profile, full.Manifests)
	if err != nil || site.Providers["domains.verification.mail"]["verification.committed-delivery@1"] != "domains.verification.adapter.mongo.committed-delivery" {
		t.Fatal("full release has no durable sender")
	}
	for _, id := range []string{"integrations.mail-delivery.send", "domains.verification.mail", "domains.verification.http", "system.http.accept", "domains.verification.runtime", "domains.verification.adapter.mongo.setup"} {
		if _, ok := graph.Units[id]; ok {
			t.Fatal("unrelated capability", id)
		}
	}
}
