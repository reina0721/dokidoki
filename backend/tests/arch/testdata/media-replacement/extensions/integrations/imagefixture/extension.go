// Package imagefixture grants three kinds of upload URL over an independent test protocol.
package imagefixture

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

type Avatar interface {
	AvatarUpload(context.Context, int64) (string, string, error)
}
type VideoCover interface {
	VideoCover(context.Context, int64) (string, string, error)
}
type GroupCover interface {
	GroupCover(context.Context, string) (string, string, error)
}

type Planned interface {
	PlanImage(context.Context, string, string) (string, time.Time, time.Time, error)
	SignImage(context.Context, string, time.Time) (string, error)
}
type Ports struct {
	Planned    Planned
	Avatar     Avatar
	VideoCover VideoCover
	GroupCover GroupCover
}
type Inputs struct {
	Endpoint string
	Client   *http.Client
}

func Load(ctx context.Context, s config.Section) (string, error) {
	endpoint, _ := s.Lookup("IMAGE_FIXTURE_ENDPOINT")
	return endpoint, ctx.Err()
}
func Bind(in Inputs) (ports Ports, err error) {
	return Ports{Planned: &planner{Inputs: in}, Avatar: avatar{in}, VideoCover: video{in}, GroupCover: group{in}}, nil
}

type avatar struct{ Inputs }
type video struct{ Inputs }
type group struct{ Inputs }

func (s avatar) AvatarUpload(ctx context.Context, id int64) (string, string, error) {
	return s.grant(ctx, "avatar", strconv.FormatInt(id, 10))
}
func (s video) VideoCover(ctx context.Context, id int64) (string, string, error) {
	return s.grant(ctx, "video", strconv.FormatInt(id, 10))
}
func (s group) GroupCover(ctx context.Context, owner string) (string, string, error) {
	return s.grant(ctx, "group", owner)
}

func (s Inputs) grant(ctx context.Context, kind, subject string) (string, string, error) {
	return s.sign(ctx, kind, subject, "")
}
func (s Inputs) sign(ctx context.Context, kind, subject, name string) (string, string, error) {
	body, err := json.Marshal(struct{ Kind, Subject, Name string }{kind, subject, name})
	if err != nil {
		return "", "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.Endpoint+"/grant-image", bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", errors.New("image signing unavailable")
	}
	var grant struct{ URL, Filename string }
	err = json.NewDecoder(resp.Body).Decode(&grant)
	return grant.URL, grant.Filename, err
}

type planner struct {
	Inputs
	counts [3]atomic.Uint64
}

func (p *planner) PlanImage(ctx context.Context, purpose, owner string) (string, time.Time, time.Time, error) {
	var kind string
	var index int
	switch purpose {
	case "avatar":
		kind = "avatar"
	case "group-cover":
		kind = "group"
		index = 1
	case "video-cover":
		kind = "video"
		index = 2
	default:
		return "", time.Time{}, time.Time{}, errors.New("unknown image purpose")
	}
	name := kind + "-" + owner
	if n := p.counts[index].Add(1); n > 1 {
		name += "~" + strconv.FormatUint(n, 10)
	}
	now := time.Now().UTC()
	return name, now, now.Add(10 * time.Minute), ctx.Err()
}
func (p *planner) SignImage(ctx context.Context, name string, _ time.Time) (string, error) {
	base, _, _ := strings.Cut(name, "~")
	kind, owner, ok := strings.Cut(base, "-")
	if !ok {
		return "", errors.New("invalid fixture name")
	}
	url, received, err := p.sign(ctx, kind, owner, name)
	if err == nil && received != name {
		return "", errors.New("unexpected provider name")
	}
	return url, err
}
