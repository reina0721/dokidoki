package videos

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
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

type OwnedCreator = transfers.OwnedCreator
type TransfersInputs struct {
	Owned       OwnedCreator
	Creator     media.ResumableUpload
	Routes      transport.Routes
	Guard       TransferGuard
	Identity    CoverIdentity
	Cookies     TransferCookies
	JSON        CoverJSON
	CoverImages CoverSigner
	Admission   admission.Policy
}

func BindTransfers(in TransfersInputs) error {
	stream := transfers.Stream{Owned: in.Owned, Creator: in.Creator, Numbers: in.Cookies}
	for _, item := range []struct {
		method, path string
		handle       http.HandlerFunc
	}{
		{"POST", "/video/tus", httpapi.AdmitStream(in.Guard, stream, in.Admission)},
		{"GET", "/video/cover/preUpload", httpapi.AdmitCover(in.Identity, in.Cookies, in.CoverImages, in.JSON, in.Admission)},
	} {
		id := item.method + " " + item.path
		if err := in.Routes.AddRoute(transport.Route{ID: id, Method: item.method, Path: item.path, OperationOwner: "video-transfer", OperationName: id, Handle: item.handle}); err != nil {
			return err
		}
	}
	return nil
}
