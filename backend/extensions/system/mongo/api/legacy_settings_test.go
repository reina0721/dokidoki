package api

import (
	"testing"
	"time"
)

type sectionMap map[string]string

func (s sectionMap) Lookup(k string) (string, bool) { v, ok := s[k]; return v, ok }

func TestHistoricalClusterSettings(t *testing.T) {
	values := sectionMap{"MONGODB_CLUSTER_HOST": "node1:27017,node2:27017", "MONGODB_NAME": "media", "MONGODB_USERNAME": "reader@example", "MONGODB_PASSWORD": "a:/?%"}
	c, err := Parse(t.Context(), values)
	if err != nil {
		t.Fatal(err)
	}
	if c.URI != "mongodb://node1:27017,node2:27017/" || c.Name != "media" || c.Username != "reader@example" || c.Password != "a:/?%" || c.Timeout != 8*time.Second || c.MaxPoolSize != 100 || c.AppName != "DokiDoki" {
		t.Fatal("incorrect cluster settings")
	}
	for _, kv := range [][2]string{{"MONGODB_TLS_CA_BASE64", "ignored"}, {"MONGODB_TIMEOUT", "0s"}} {
		values[kv[0]] = kv[1]
		if _, err := Parse(t.Context(), values); err == nil {
			t.Error("should reject", kv[0])
		}
		delete(values, kv[0])
	}
}
