package cfstream

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/cfstream/api"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/cfstream/internal/client"
)

type Settings = client.Settings

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	cfg, err := client.Load(ctx, s)
	if err == nil {
		cfg.Budget, err = dependency.LoadPolicy(s, "VIDEO_UPLOAD_DEPENDENCY_POLICY", "DEPENDENCY_CFSTREAM_POLICY")
	}
	return cfg, err
}

type Inputs struct {
	Settings Settings
	Client   *http.Client
	Gates    dependency.Factory
}

func Bind(in Inputs) (creator api.Creator, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "video.upload", LegacyMetric: "cfstream"}, in.Settings.Budget)
	if err != nil {
		return nil, err
	}
	return client.NewWithGate(in.Settings, in.Client, gate), nil
}

// BindReservations supplies the provider-neutral capability used by the site.
func BindReservations(in Inputs) (reservations media.ResumableUpload, err error) {
	source, err := Bind(in)
	if err != nil {
		return nil, err
	}
	return reservationsView{source}, nil
}

type reservationsView struct{ source api.Creator }

func (v reservationsView) ForTUS(request media.TUSCreation) media.OpenSession {
	return func(ctx context.Context, intent media.UploadIntent) (media.Session, error) {
		if intent.ReservationID == "" || intent.Owner == "" || intent.Purpose != "video-stream" {
			return media.Session{}, errors.New("missing upload reservation")
		}
		loc, err := v.source.Create(ctx, request.Length, request.Metadata)
		return media.Session{Destination: loc}, err
	}
}
