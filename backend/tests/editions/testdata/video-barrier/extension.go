// Package videobarrier pauses the real moderation process on either side of a
// durable short transaction. The test coordinator can then kill the process.
package videobarrier

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"net/http"
	"strconv"
)

type Inputs struct {
	Publication api.Publication
	Endpoint    string
}
type decorated struct {
	api.Publication
	endpoint string
}

func Load(ctx context.Context, s config.Section) (string, error) {
	v, _ := s.Lookup("VIDEO_TEST_BARRIER")
	return v, ctx.Err()
}
func Bind(in Inputs) (result api.Publication, err error) {
	return decorated{in.Publication, in.Endpoint}, nil
}
func (d decorated) pause(ctx context.Context, phase string, id int64) error {
	if d.endpoint == "" {
		return nil
	}
	r, err := http.NewRequestWithContext(ctx, "POST", d.endpoint+"/"+phase+"/"+strconv.FormatInt(id, 10), nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode == 202 {
		return transaction.ErrCommitUnknown
	}
	if resp.StatusCode != 204 {
		return errors.New("test barrier rejected")
	}
	return nil
}
func (d decorated) PrepareModeration(ctx context.Context, id, uid int64, token string, change api.Change) (api.ReviewPlan, error) {
	p, err := d.Publication.PrepareModeration(ctx, id, uid, token, change)
	if err == nil {
		err = d.pause(ctx, "prepared", id)
	}
	return p, err
}
func (d decorated) CommitModeration(ctx context.Context, id, uid int64, token string, change api.Change, p api.ReviewPlan) (bool, error) {
	if err := d.pause(ctx, "remote-done", id); err != nil {
		return false, err
	}
	changed, err := d.Publication.CommitModeration(ctx, id, uid, token, change, p)
	if err == nil {
		err = d.pause(ctx, "finalized", id)
	}
	return changed, err
}
