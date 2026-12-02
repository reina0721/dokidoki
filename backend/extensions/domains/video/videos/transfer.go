package videos

import (
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/httpapi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/transfers"
)

type TransferGuard = httpapi.TransferGuard
type CoverIdentity = httpapi.CoverIdentity
type TransferCookies = httpapi.TransferCookies
type CoverJSON = httpapi.CoverJSON
type CoverSigner = httpapi.CoverSigner
type StreamCreator = transfers.Creator

type TransferDeps struct {
	Guard    TransferGuard
	Identity CoverIdentity
	Cookies  TransferCookies
	JSON     CoverJSON
	Images   CoverSigner
	Stream   StreamCreator
}

func RegisterTransfers(out transport.Routes, deps TransferDeps) error {
	stream := transfers.Stream{Creator: deps.Stream, Numbers: deps.Cookies}
	for _, item := range []struct {
		method, path string
		handle       http.HandlerFunc
	}{
		{"POST", "/video/tus", httpapi.CreateStream(deps.Guard, stream)},
		{"GET", "/video/cover/preUpload", httpapi.CoverUpload(deps.Identity, deps.Cookies, deps.Images, deps.JSON)},
	} {
		id := item.method + " " + item.path
		if err := out.AddRoute(transport.Route{ID: id, Method: item.method, Path: item.path, OperationOwner: "video-transfer", OperationName: id, Handle: item.handle}); err != nil {
			return err
		}
	}
	return nil
}
