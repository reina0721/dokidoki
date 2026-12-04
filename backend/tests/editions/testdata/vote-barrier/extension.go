// Package votebarrier synchronizes the test client immediately before the
// real account lock. The checked-in release selects no test units.
package votebarrier

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"net/http"
)

type Lock interface {
	LockSession(context.Context, string, string) (int64, func() error, error)
}
type Inputs struct {
	Endpoint string
	Lock     Lock
}

func Load(ctx context.Context, c config.Section) (string, error) {
	url, _ := c.Lookup("VOTE_TEST_BARRIER")
	if url == "" {
		return "", errors.New("missing vote barrier endpoint")
	}
	return url, ctx.Err()
}
func Bind(in Inputs) (result Lock, err error) { return in, nil }
func (in Inputs) LockSession(ctx context.Context, uuid, token string) (int64, func() error, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", in.Endpoint, nil)
	if err != nil {
		return 0, nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	res.Body.Close()
	if res.StatusCode != 204 {
		return 0, nil, errors.New("vote barrier interrupted")
	}
	return in.Lock.LockSession(ctx, uuid, token)
}
