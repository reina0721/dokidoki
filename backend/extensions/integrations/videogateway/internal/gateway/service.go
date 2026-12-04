package gateway

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"net/http"
)

type Service struct {
	Endpoint, Token string
	Client          *http.Client
	Gate            dependency.Gate
}

func (p Service) ForTUS(wire media.TUSCreation) media.OpenSession {
	return func(ctx context.Context, intent media.UploadIntent) (media.Session, error) {
		if intent.ReservationID == "" || intent.Owner == "" || intent.Purpose != "video-stream" {
			return media.Session{}, errors.New("missing upload reservation")
		}
		var grant struct{ Location string }
		request := struct {
			media.TUSCreation
			media.UploadIntent
		}{wire, intent}
		if err := transport.PostJSON(ctx, p.Client, p.Endpoint, "reserve", p.Token, p.Gate, request, &grant, func() bool { return grant.Location != "" }); err != nil {
			return media.Session{}, err
		}
		return media.Session{Destination: grant.Location}, nil
	}
}
func (p Service) VerifyCompletion(ctx context.Context, receipt string) (media.Completion, error) {
	var evidence media.Completion
	if len(receipt) == 0 || len(receipt) > 4096 {
		return evidence, errors.New("invalid upload receipt")
	}
	err := transport.PostJSON(ctx, p.Client, p.Endpoint, "verify-upload", p.Token, p.Gate, struct{ Receipt string }{receipt}, &evidence, func() bool {
		return evidence.ReservationID != "" && evidence.Owner != "" && evidence.Object != "" && evidence.Version != "" && evidence.Playback != "" && evidence.Bytes >= 0
	})
	return evidence, err
}
