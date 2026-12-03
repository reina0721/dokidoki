package persistence

import (
	"go.mongodb.org/mongo-driver/v2/bson"
	"strings"
	"testing"
)

var encodedDetailProjection []byte

// Both branches marshal the same public fields through the production BSON
// encoder. The first reconstructs the strict reader's pre-batch projection.
func BenchmarkDetailProjectionEncoding(b *testing.B) {
	for _, mode := range []string{"per-request", "shared-fields"} {
		b.Run(mode, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				projection := detailProjection
				if mode == "per-request" {
					projection = fields(cardFields + " videoPart uploaderUUID editDateTime videoCategory copyright videoTagList ensureOriginal pushToFeed")
					author := bson.M{}
					for _, field := range strings.Fields("uid username userNickname avatar userBannerImage signature") {
						author[field] = "$author." + field
					}
					projection["uploaderInfo"] = author
				}
				var err error
				encodedDetailProjection, err = bson.Marshal(projection)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
