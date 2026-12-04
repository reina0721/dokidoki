package nativeidentity_test

import (
	"testing"

	relationships "github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/adapters/mongo"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
)

var _ func(relationships.Database) (api.Following, api.FeedAuthors, error) = relationships.RegisterRead

func TestRelationshipEmbedding(t *testing.T) {
	following, authors, err := relationships.RegisterRead(nil)
	if err != nil || following == nil || authors == nil {
		t.Fatalf("native readers: %v, %v, %v", following, authors, err)
	}
}
