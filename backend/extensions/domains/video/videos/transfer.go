package videos

import (
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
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
	return registerTransfers(out, deps, nil)
}

func BindTransfers(out transport.Routes, guard TransferGuard, identity CoverIdentity, cookies TransferCookies, json CoverJSON, images CoverSigner, stream StreamCreator, policy admission.Policy) error {
	return registerTransfers(out, TransferDeps{guard, identity, cookies, json, images, stream}, policy)
}

func registerTransfers(out transport.Routes, deps TransferDeps, policy admission.Policy) error {
	stream := transfers.Stream{Creator: deps.Stream, Numbers: deps.Cookies}
	for _, item := range []struct {
		method, path string
		handle       http.HandlerFunc
	}{
		{"POST", "/video/tus", httpapi.AdmitStream(deps.Guard, stream, policy)},
		{"GET", "/video/cover/preUpload", httpapi.AdmitCover(deps.Identity, deps.Cookies, deps.Images, deps.JSON, policy)},
	} {
		id := item.method + " " + item.path
		if err := out.AddRoute(transport.Route{ID: id, Method: item.method, Path: item.path, OperationOwner: "video-transfer", OperationName: id, Handle: item.handle}); err != nil {
			return err
		}
	}
	return nil
}
