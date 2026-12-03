package httpapi_test

import (
	"context"
	"encoding/json"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/ballot"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/httpapi"
)

type store struct{ err error }

func (s store) ChangeVideoVote(context.Context, int64, string, string, bool, bool) (int64, error) {
	return 0, s.err
}

func TestCancelledVoteUsesZeroCountAndRepeatedVoteOmitsBothCounts(t *testing.T) {
	for _, test := range []struct {
		err  error
		want string
	}{
		{nil, `{"success":true,"message":"取消视频点踩成功","videoDownvoteCount":0}`},
		{api.ErrAbsent, `{"success":false,"message":"取消视频点踩失败，用户未点踩"}`},
		{api.ErrExists, `{"success":false,"message":"取消视频点踩失败，用户已点踩"}`},
	} {
		out := ballot.Ballot{Store: store{test.err}}.Change(t.Context(), 2, "actor", "proof", ballot.Down, ballot.Cancel)
		data, err := json.Marshal(httpapi.Render(out))
		if err != nil || string(data) != test.want {
			t.Fatal(string(data), err)
		}
	}
}
