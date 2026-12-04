package nativeidentity_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships"
)

func TestRelationshipEmbedding(t *testing.T) {
	ports, err := relationships.BindRead(nil)
	following, authors := ports.Following, ports.FeedAuthors
	if err != nil || following == nil || authors == nil {
		t.Fatalf("native readers: %v, %v, %v", following, authors, err)
	}
}
