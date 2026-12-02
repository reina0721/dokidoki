package members

import (
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/http"
	"testing"
)

func TestOversizedOperationReturnsItsOwnFlagsBeforeStorage(t *testing.T) {
	ids := make([]float64, 51)
	for _, action := range []httpapi.FeedGroupAction{httpapi.GroupCreate, httpapi.GroupAdd, httpapi.GroupRemove} {
		reply := (Actions{}).Change(t.Context(), action, "actor", httpapi.FeedGroupInput{InitialIDs: ids, MemberIDs: ids})
		if reply.Success || reply.TooMany == nil || !*reply.TooMany || (reply.Overload != nil) != (action == httpapi.GroupAdd) {
			t.Fatal(action, reply)
		}
	}
}
