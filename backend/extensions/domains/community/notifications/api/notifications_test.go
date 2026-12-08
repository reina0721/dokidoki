package api_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
)

func TestCategoryForEventMappings(t *testing.T) {
	cases := []struct {
		eventType string
		wantCat   string
		wantOK    bool
	}{
		// Existing mappings
		{api.EventCommentReply, api.CategoryReply, true},
		{api.EventMention, api.CategoryMention, true},
		{api.EventLike, api.CategoryInteraction, true},
		{api.EventCoin, api.CategoryInteraction, true},
		{api.EventFavorite, api.CategoryInteraction, true},
		{api.EventRepost, api.CategoryInteraction, true},
		{api.EventNewFollower, api.CategoryFollow, true},
		{api.EventSpecialPublish, api.CategorySubscription, true},
		{api.EventLiveStart, api.CategorySubscription, true},
		{api.EventQuestionAnswer, api.CategorySubscription, true},
		{api.EventCollectionUpdate, api.CategorySubscription, true},
		{api.EventAnthologyUpdate, api.CategorySubscription, true},
		{api.EventSeriesUpdate, api.CategorySubscription, true},
		{api.EventReviewResult, api.CategorySystem, true},
		{api.EventBadgeGrant, api.CategorySystem, true},
		{api.EventSecurityAlert, api.CategorySystem, true},
		{api.EventReportReceipt, api.CategorySystem, true},
		{api.EventPenalty, api.CategorySystem, true},
		{api.EventAppealResult, api.CategorySystem, true},
		{api.EventSystemNotice, api.CategorySystem, true},
		// Phase 4 cross-domain event mappings
		{api.EventQuestionInvite, api.CategoryMention, true},
		{api.EventBountySettled, api.CategorySystem, true},
		{api.EventWikiProposal, api.CategorySystem, true},
		{api.EventBrandDeal, api.CategorySystem, true},
		{api.EventSponsorship, api.CategorySystem, true},
		{api.EventCommerceOrder, api.CategorySystem, true},
		// Unknown event
		{"unknown_event", "", false},
	}

	for _, tc := range cases {
		gotCat, gotOK := api.CategoryForEvent(tc.eventType)
		if gotCat != tc.wantCat || gotOK != tc.wantOK {
			t.Errorf("CategoryForEvent(%q) = (%q, %v), want (%q, %v)", tc.eventType, gotCat, gotOK, tc.wantCat, tc.wantOK)
		}
	}
}
