package nativeidentity_test

import (
	"testing"

	history "github.com/reina0721/dokidoki/backend/extensions/domains/library/history/adapters/mongo"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
)

var _ func(history.Database, history.CollectionSource) (api.Recorder, error) = history.RegisterWatch

func TestHistoryEmbedding(t *testing.T) {
	recorder, err := history.RegisterWatch(nil, nil)
	if err != nil || recorder == nil {
		t.Fatalf("native watch recorder: %v, %v", recorder, err)
	}
}
