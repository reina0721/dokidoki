package nativeidentity_test

import (
	"testing"

	relationships "github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/adapters/mongo"
)

func TestRelationshipReadCapabilities(t *testing.T) {
	ports, err := relationships.BindRead(nil)
	if err != nil || ports.Following == nil || ports.FeedAuthors == nil {
		t.Fatal("native readers", ports, err)
	}
}
