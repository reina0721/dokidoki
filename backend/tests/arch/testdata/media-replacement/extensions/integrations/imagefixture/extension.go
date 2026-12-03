// Package imagefixture grants three kinds of upload URL over an independent test protocol.
package imagefixture

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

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

type Ports struct {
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
	return Ports{Avatar: avatar{in}, VideoCover: video{in}, GroupCover: group{in}}, nil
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
	body, err := json.Marshal(struct{ Kind, Subject string }{kind, subject})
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
