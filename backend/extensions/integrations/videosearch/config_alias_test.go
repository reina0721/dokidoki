package videosearch_test

import (
	native "github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch"
	"strings"
	"testing"
)

func TestCanonicalSearchSettingsCompareSpellingAndNodeOrder(t *testing.T) {
	for _, p := range []struct{ canonical, legacy string }{{"VIDEO_SEARCH_ENDPOINTS", "ELASTICSEARCH_CLUSTER_HOST"}, {"VIDEO_SEARCH_TARGET", "ELASTICSEARCH_VIDEO_INDEX"}, {"VIDEO_SEARCH_SHARED_USER", "ELASTICSEARCH_ADMIN_USERNAME"}, {"VIDEO_SEARCH_SHARED_PASSWORD", "ELASTICSEARCH_ADMIN_PASSWORD"}, {"VIDEO_SEARCH_READ_USER", "ELASTICSEARCH_READ_USERNAME"}, {"VIDEO_SEARCH_READ_PASSWORD", "ELASTICSEARCH_READ_PASSWORD"}, {"VIDEO_SEARCH_WRITE_USER", "ELASTICSEARCH_WRITE_USERNAME"}, {"VIDEO_SEARCH_WRITE_PASSWORD", "ELASTICSEARCH_WRITE_PASSWORD"}} {
		in := section{}
		if strings.Contains(p.canonical, "_READ_") || strings.Contains(p.canonical, "_WRITE_") {
			for _, k := range []string{"VIDEO_SEARCH_READ_USER", "VIDEO_SEARCH_READ_PASSWORD", "VIDEO_SEARCH_WRITE_USER", "VIDEO_SEARCH_WRITE_PASSWORD"} {
				in[k] = "alpha"
			}
		}
		in[p.canonical] = "alpha"
		in[p.legacy] = "alpha"
		if _, err := native.LoadAccess(t.Context(), in); err != nil {
			t.Fatal(p.canonical, err)
		}
		in[p.legacy] = "bravo"
		if _, err := native.LoadAccess(t.Context(), in); err == nil || strings.Contains(err.Error(), "bravo") || !strings.Contains(err.Error(), p.canonical) {
			t.Fatal("conflict was accepted or revealed its value", p.canonical, err)
		}
	}
	in := section{"VIDEO_SEARCH_ENDPOINTS": "https://one.local, http://two.local", "ELASTICSEARCH_CLUSTER_HOST": " one.local/,http://two.local/"}
	if _, err := native.LoadAccess(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	in["ELASTICSEARCH_CLUSTER_HOST"] = "http://two.local,one.local"
	if _, err := native.LoadAccess(t.Context(), in); err == nil {
		t.Fatal("changed node failover order was accepted")
	}
}
