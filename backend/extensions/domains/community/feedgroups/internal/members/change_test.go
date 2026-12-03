package members

import (
	"testing"
)

func TestOversizedOperationReturnsItsOwnFlagsBeforeStorage(t *testing.T) {
	ids := make([]float64, 51)
	for _, action := range []Action{Create, Add, Remove} {
		reply := (Actions{}).Change(t.Context(), action, "actor", Input{IDs: ids})
		if reply.State != TooManyIDs {
			t.Fatal(action, reply)
		}
	}
}
