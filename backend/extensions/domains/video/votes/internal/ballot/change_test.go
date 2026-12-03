package ballot

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
	"testing"
)

type mutationStore struct {
	id           int64
	uuid, token  string
	down, cancel bool
	err          error
}

func (s *mutationStore) ChangeVideoVote(_ context.Context, id int64, uuid, token string, down, cancel bool) (int64, error) {
	s.id, s.uuid, s.token, s.down, s.cancel = id, uuid, token, down, cancel
	return 0, s.err
}
func TestChangeCarriesActionAndCommitOutcome(t *testing.T) {
	for _, direction := range []Direction{Up, Down} {
		for _, action := range []Action{Cast, Cancel} {
			for _, failure := range []error{nil, api.ErrMissingUID, api.ErrInvalidSession, api.ErrAbsent, api.ErrExists, context.Canceled} {
				s := &mutationStore{err: failure}
				result := (Ballot{Store: s}).Change(t.Context(), 27, "viewer", "token", direction, action)
				if result.Direction != direction || result.Action != action || result.Count != 0 || !errors.Is(result.Err, failure) || s.down != (direction == Down) || s.cancel != (action == Cancel) || s.id != 27 || s.uuid != "viewer" || s.token != "token" {
					t.Fatal(result, s)
				}
			}
		}
	}
}
