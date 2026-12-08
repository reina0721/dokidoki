package store

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func TestCertSequenceRecovery(t *testing.T) {
	ctx := t.Context()
	s := &PlaygroundsStore{Store: datastoretest.NewStore(t, "domains.playgrounds", Schema())}
	if err := s.col(colAchievementUnlocks).InsertOne(ctx, datastore.Document{"achievementId": "a", "accountId": "one", "certNumber": int64(73)}); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		id   string
		want int64
	}{{"a", 74}, {"b", 1}, {"a", 75}} {
		if n, err := s.nextCertSequence(ctx, tt.id); err != nil || n != tt.want {
			t.Fatalf("certificate %s = %d, want %d: %v", tt.id, n, tt.want, err)
		}
	}
}
