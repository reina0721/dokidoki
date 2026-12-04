// Package mediafixture implements an independent test protocol with no vendor imports.
package mediafixture

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

type Query = struct{ Keyword string }
type Matches = struct{ IDs []int64 }
type Document = struct {
	VideoID                            int64
	Title, Description, Category, Tags json.RawMessage
}
type Candidates interface {
	Enabled() bool
	Candidates(context.Context, Query) (Matches, error)
}
type Projections interface {
	Enabled() bool
	Publish(context.Context, Document) error
	Delete(context.Context, int64) error
}
type Inputs struct {
	Endpoint string
	Client   *http.Client
}
type Ports struct {
	Upload     media.ResumableUpload
	Candidates Candidates
	Projection Projections
}

func Load(ctx context.Context, s config.Section) (string, error) {
	url, _ := s.Lookup("MEDIA_FIXTURE_ENDPOINT")
	return url, ctx.Err()
}
func Bind(in Inputs) (ports Ports, err error) {
	p := peer{in}
	return Ports{Upload: p, Candidates: p, Projection: p}, nil
}

type peer struct{ Inputs }

func (p peer) Enabled() bool { return p.Endpoint != "" }
func (p peer) call(ctx context.Context, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.Endpoint+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	resp, err := p.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("fixture peer rejected request")
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
func (p peer) ForTUS(in media.TUSCreation) media.OpenSession {
	return func(ctx context.Context, intent media.UploadIntent) (media.Session, error) {
		var out struct{ Location string }
		err := p.call(ctx, "/reserve", in, &out)
		return media.Session{Destination: out.Location}, err
	}
}
func (p peer) Candidates(ctx context.Context, in Query) (Matches, error) {
	var out Matches
	err := p.call(ctx, "/find", in, &out)
	return out, err
}
func (p peer) Publish(ctx context.Context, doc Document) error {
	return p.call(ctx, "/publish", struct {
		ID                                 int64
		Title, Description, Category, Tags string
	}{doc.VideoID, string(doc.Title), string(doc.Description), string(doc.Category), string(doc.Tags)}, nil)
}
func (p peer) Delete(ctx context.Context, id int64) error { return p.call(ctx, "/withdraw", id, nil) }
