package api_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/reactions/api"
)

func TestValidTargetType(t *testing.T) {
	supported := []string{
		api.TargetTypeVideo,
		api.TargetTypeMoment,
		api.TargetTypeArticle,
		api.TargetTypeComment,
		api.TargetTypeIllustration,
		api.TargetTypePost,
		api.TargetTypeAnswer,
		api.TargetTypePodcast,
		api.TargetTypeEntry,
		api.TargetTypeManga,
		api.TargetTypePhoto,
		api.TargetTypeQuestion,
		api.TargetTypePoll,
		api.TargetTypeDebate,
	}
	for _, targetType := range supported {
		if !api.ValidTargetType(targetType) {
			t.Errorf("ValidTargetType(%q) = false, want true", targetType)
		}
	}
	for _, invalid := range []string{"", "unknown", "VIDEO", "tag"} {
		if api.ValidTargetType(invalid) {
			t.Errorf("ValidTargetType(%q) = true, want false", invalid)
		}
	}
}
